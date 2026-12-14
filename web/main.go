// Command console is the browser front door: it shows what the cluster says, as
// the person who signed in.
//
// It holds no data of its own. Everything it renders comes from the Kubernetes API
// with the visitor's own token, so the cluster's RBAC is the only authorisation
// there is — no user list here, no second permission system, no storage to keep in
// sync.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"chainee.org/chainee/web/internal/adapters/httpapi"
	"chainee.org/chainee/web/internal/adapters/kube"
	"chainee.org/chainee/web/internal/core"
)

type config struct {
	Issuer       string // OIDC issuer, exact: it must match the iss claim
	ClientID     string
	ClientSecret string
	RedirectURL  string // must match the registered redirect URI exactly
	Listen       string
	APIServer    string // https://127.0.0.1:6443
	APICAFile    string
	// SATokenFile holds the console's own read-only token. It is a file rather
	// than a projected token because the console is a host service, not a pod.
	SATokenFile string

	// UIRoot is the directory holding the built front end.
	UIRoot string

	// discovered, not guessed: Authentik's authorize endpoint is global, not under
	// the issuer's path, and hardcoding the layout is how this broke once already
	AuthorizeURL  string
	TokenURL      string
	EndSessionURL string
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// session is what signing in produced. It is held in memory: one process, no
// persistence, and a restart signs everyone out. That is the honest shape until
// there is a reason to remember.
type session struct {
	ID          string
	Username    string
	Email       string
	Groups      []string
	AccessToken string
	ExpiresAt   time.Time
}

type server struct {
	cfg    config
	api    *kube.Client
	http   *http.Client
	client *http.Client // talks to the API server with the visitor's token

	mu       sync.Mutex
	sessions map[string]*session
	cache    *core.MemoryCache
	pending  map[string]string // state -> code verifier
}

func main() {
	cfg := config{
		Issuer:       strings.TrimRight(env("OIDC_ISSUER", ""), "/") + "/",
		ClientID:     os.Getenv("OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		RedirectURL:  os.Getenv("OIDC_REDIRECT_URL"),
		Listen:       env("LISTEN", "127.0.0.1:8080"),
		APIServer:    env("API_SERVER", "https://127.0.0.1:6443"),
		APICAFile:    env("API_CA_FILE", "/var/lib/rancher/k3s/server/tls/server-ca.crt"),
		SATokenFile:  env("SA_TOKEN_FILE", "/etc/chainee/sa-token"),
		UIRoot:       env("UI_ROOT", "/usr/share/chainee/ui"),
	}
	for name, v := range map[string]string{
		"OIDC_ISSUER": cfg.Issuer, "OIDC_CLIENT_ID": cfg.ClientID,
		"OIDC_CLIENT_SECRET": cfg.ClientSecret, "OIDC_REDIRECT_URL": cfg.RedirectURL,
	} {
		if v == "" {
			log.Fatalf("%s is required", name)
		}
	}

	// the API server presents a certificate from its own CA, which is not in the
	// system store: trusting exactly that file is enough, and trusting less would
	// not work
	ca, err := os.ReadFile(cfg.APICAFile)
	if err != nil {
		log.Fatalf("cannot read the API CA: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		log.Fatal("the API CA file holds no certificate")
	}

	if err := discover(&cfg, &http.Client{Timeout: 15 * time.Second}); err != nil {
		log.Fatalf("OIDC discovery: %v", err)
	}

	saToken, err := os.ReadFile(cfg.SATokenFile)
	if err != nil {
		log.Fatalf("cannot read the service account token: %v", err)
	}
	api := kube.New(cfg.APIServer, strings.TrimSpace(string(saToken)), apiClient(pool))

	s := &server{
		cfg:      cfg,
		api:      api,
		http:     &http.Client{Timeout: 15 * time.Second},
		client:   apiClient(pool),
		sessions: map[string]*session{},
		cache:    core.NewMemoryCache(),
		pending:  map[string]string{},
	}

	web := &httpapi.API{
		Sessions: sessionPort{s},
		Projects: s.api,
		Detail:   s.api,
		Editor:   s.api,
		Specs:    s.api,
		Audit:    s.api,
		Teams:    s.api,
		Admin:    s.api,
		Catalog:  s.api.Catalog,
		Discover: func(ctx context.Context, cs core.Session) (core.Discovery, error) {
			return core.Discover(ctx, cs, s.api, s.api, s.cache, realClock{})
		},
		Forget: func(cs core.Session) {
			// a write changes what this person is in, so the cache that answers their
			// menu must not outlive it
			if cs.ID != "" {
				s.cache.Drop("discovery:" + cs.ID)
			}
		},
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", web.Handler())
	mux.HandleFunc("/login", s.login)
	mux.HandleFunc("/auth/callback", s.callback)
	mux.HandleFunc("/logout", s.logout)
	mux.Handle("/", http.HandlerFunc(s.ui))

	log.Printf("console listening on %s, issuer %s", cfg.Listen, cfg.Issuer)
	srv := &http.Server{Addr: cfg.Listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

// secure marks cookies Secure. It is on by default; a local http run turns it off
// with INSECURE_COOKIES=1, which is a debugging affordance and never a deployment.
func (s *server) secure() bool { return os.Getenv("INSECURE_COOKIES") != "1" }

// apiClient trusts exactly the cluster's CA, which is not in the system store.
func apiClient(pool *x509.CertPool) *http.Client {
	return &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}},
	}
}

// discover reads the provider's metadata, so the endpoint layout is the issuer's
// business rather than an assumption baked in here.
func discover(cfg *config, c *http.Client) error {
	resp, err := c.Get(cfg.Issuer + ".well-known/openid-configuration")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("discovery returned %d", resp.StatusCode)
	}
	var doc struct {
		Issuer        string `json:"issuer"`
		Authorization string `json:"authorization_endpoint"`
		Token         string `json:"token_endpoint"`
		EndSession    string `json:"end_session_endpoint"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return err
	}
	if doc.Issuer != cfg.Issuer {
		// the API server compares iss exactly; a mismatch here would mean every
		// token this console hands out is rejected there
		return fmt.Errorf("issuer mismatch: configured %q, provider says %q", cfg.Issuer, doc.Issuer)
	}
	cfg.AuthorizeURL, cfg.TokenURL, cfg.EndSessionURL = doc.Authorization, doc.Token, doc.EndSession
	return nil
}

// sessionPort exposes the in-memory sessions to the JSON API, which knows only the
// interface.
type sessionPort struct{ s *server }

func (p sessionPort) Current(r *http.Request) (core.Session, bool) {
	sess := p.s.current(r)
	if sess == nil {
		return core.Session{}, false
	}
	return sess.core(), true
}

// ui serves the built front end from disk, and sends anyone without a session to the
// splash first: the UI itself has no login of its own.
func (s *server) ui(w http.ResponseWriter, r *http.Request) {
	// Assets are served as files to everyone, session or not: the splash is built
	// from the same bundle as the app, so a signed-out visitor must get the css and
	// fonts it references, not the splash again.
	if strings.Contains(path.Base(r.URL.Path), ".") {
		http.FileServer(http.Dir(s.cfg.UIRoot)).ServeHTTP(w, r)
		return
	}
	if s.current(r) == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-store")
		_ = splash.Execute(w, splashData{Ended: r.URL.Query().Get("ended") != ""})
		return
	}
	// A generated single-page app has no file for a route it could not know at build
	// time, and a project created after the build is exactly that. Anything that is
	// not a file and does not look like an asset is a route, so either the generated
	// page or the app shell answers it.
	target := filepath.Join(s.cfg.UIRoot, filepath.Clean(r.URL.Path), "index.html")
	if _, err := os.Stat(target); err != nil {
		target = filepath.Join(s.cfg.UIRoot, "200.html")
	}
	// served by hand, not by the file server, which redirects any /index.html back to
	// the directory and would loop or answer with nothing
	s.serveFile(w, r, target)
}

func (s *server) serveFile(w http.ResponseWriter, r *http.Request, name string) {
	f, err := os.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close() //nolint:errcheck // read-only
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, filepath.Base(name), st.ModTime(), f)
}

func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func (s *server) current(r *http.Request) *session {
	c, err := r.Cookie("console")
	if err != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[c.Value]
	if !ok || time.Now().After(sess.ExpiresAt) {
		return nil
	}
	sess.ID = c.Value
	return sess
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	state := random(24)
	verifier := random(48)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	s.mu.Lock()
	s.pending[state] = verifier
	s.mu.Unlock()

	q := url.Values{
		"client_id":             {s.cfg.ClientID},
		"redirect_uri":          {s.cfg.RedirectURL},
		"response_type":         {"code"},
		"scope":                 {"openid email profile groups"},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	// the state is bound to this browser for the round trip
	http.SetCookie(w, &http.Cookie{Name: "state", Value: state, Path: "/", HttpOnly: true, Secure: s.secure(), SameSite: http.SameSiteLaxMode, MaxAge: 600})
	http.Redirect(w, r, s.cfg.AuthorizeURL+"?"+q.Encode(), http.StatusFound)
}

func (s *server) callback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie("state")
	if err != nil || c.Value != r.URL.Query().Get("state") {
		http.Error(w, "state mismatch: start again from /login", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	verifier, ok := s.pending[c.Value]
	delete(s.pending, c.Value)
	s.mu.Unlock()
	if !ok {
		http.Error(w, "unknown state: start again from /login", http.StatusBadRequest)
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		http.Error(w, "the identity provider refused: "+e, http.StatusUnauthorized)
		return
	}

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {r.URL.Query().Get("code")},
		"redirect_uri":  {s.cfg.RedirectURL},
		"client_id":     {s.cfg.ClientID},
		"client_secret": {s.cfg.ClientSecret},
		"code_verifier": {verifier},
	}
	resp, err := s.http.PostForm(s.cfg.TokenURL, form)
	if err != nil {
		http.Error(w, "token exchange failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		http.Error(w, fmt.Sprintf("token exchange returned %d: %s", resp.StatusCode, truncate(body, 300)), http.StatusBadGateway)
		return
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.IDToken == "" {
		http.Error(w, "the token response held no id_token", http.StatusBadGateway)
		return
	}

	claims, err := claimsOf(tok.IDToken)
	if err != nil {
		http.Error(w, "cannot read the id_token: "+err.Error(), http.StatusBadGateway)
		return
	}

	// The token came straight from the issuer over TLS in a server-to-server call,
	// so its contents are trusted without a second signature check here. Anything
	// that later accepts a token from somewhere else must verify it.
	sess := &session{
		Username:    str(claims["preferred_username"]),
		Email:       str(claims["email"]),
		Groups:      strs(claims["groups"]),
		AccessToken: tok.AccessToken,
		ExpiresAt:   time.Now().Add(time.Duration(max(tok.ExpiresIn, 60)) * time.Second),
	}
	if sess.Username == "" {
		sess.Username = sess.Email
	}

	id := random(32)
	s.mu.Lock()
	s.sessions[id] = sess
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{Name: "console", Value: id, Path: "/", HttpOnly: true, Secure: s.secure(), SameSite: http.SameSiteLaxMode, MaxAge: tok.ExpiresIn})
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("console"); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
		s.cache.Drop("discovery:" + c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "console", Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true})
	http.Redirect(w, r, s.cfg.EndSessionURL, http.StatusFound)
}

// can reports whether the visitor may do something, by asking the cluster. The
// answer is the cluster's, not ours: that is the whole point of holding no
// permission list.
func (s *server) can(ctx context.Context, sess *session, group, resource, verb string) bool {
	review := map[string]any{
		"apiVersion": "authorization.k8s.io/v1",
		"kind":       "SelfSubjectAccessReview",
		"spec": map[string]any{"resourceAttributes": map[string]any{
			"group": group, "resource": resource, "verb": verb,
		}},
	}
	payload, _ := json.Marshal(review)
	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.APIServer+"/apis/authorization.k8s.io/v1/selfsubjectaccessreviews", strings.NewReader(string(payload)))
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+sess.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out struct {
		Status struct {
			Allowed bool `json:"allowed"`
		} `json:"status"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return false
	}
	return out.Status.Allowed
}

func claimsOf(idToken string) (map[string]any, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("not a JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, json.Unmarshal(raw, &out)
}

func str(v any) string { s, _ := v.(string); return s }

func strs(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "…"
}
