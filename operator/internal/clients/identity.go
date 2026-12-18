// Package clients talks to the bricks. No controller speaks HTTP directly.
package clients

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Identity is the user directory capability.
type Identity struct {
	BaseURL string
	Token   string
	http    *http.Client
}

// NewIdentity builds a directory client.
func NewIdentity(baseURL, token string) *Identity {
	return &Identity{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, http: &http.Client{}}
}

func (i *Identity) call(method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, i.BaseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+i.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := i.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, truncate(payload, 200))
	}
	if out != nil && len(payload) > 0 {
		return json.Unmarshal(payload, out)
	}
	return nil
}

// Group returns a group id by name, or empty when absent.
func (i *Identity) Group(name string) (string, error) {
	var res struct {
		Results []struct {
			PK   json.RawMessage `json:"pk"`
			Name string          `json:"name"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/core/groups/?name="+url.QueryEscape(name), nil, &res); err != nil {
		return "", err
	}
	for _, g := range res.Results {
		if g.Name == name {
			return pkString(g.PK), nil
		}
	}
	return "", nil
}

// EnsureGroup creates the group when missing.
func (i *Identity) EnsureGroup(name string) (string, error) {
	if pk, err := i.Group(name); err != nil || pk != "" {
		return pk, err
	}
	var out struct {
		PK json.RawMessage `json:"pk"`
	}
	err := i.call("POST", "/api/v3/core/groups/", map[string]any{"name": name}, &out)
	return pkString(out.PK), err
}

// User returns a user id by email.
func (i *Identity) User(handle string) (string, error) {
	var res struct {
		Results []struct {
			PK    json.RawMessage `json:"pk"`
			Email string          `json:"email"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/core/users/?email="+url.QueryEscape(handle), nil, &res); err != nil {
		return "", err
	}
	for _, u := range res.Results {
		if u.Email == handle {
			return pkString(u.PK), nil
		}
	}
	return "", nil
}

// EnsureUser creates the user in the group when missing, returning its id and a
// generated password when the user was created.
func (i *Identity) EnsureUser(handle, groupPK string) (string, string, error) {
	if pk, err := i.User(handle); err != nil || pk != "" {
		return pk, "", err
	}
	var out struct {
		PK json.RawMessage `json:"pk"`
	}
	username := UsernameFor(handle, func(name string) (string, bool) {
		res := struct {
			Results []struct {
				Email string `json:"email"`
			} `json:"results"`
		}{}
		if err := i.call("GET", "/api/v3/core/users/?username="+url.QueryEscape(name), nil, &res); err != nil {
			return "", false
		}
		if len(res.Results) == 0 {
			return "", false
		}
		return res.Results[0].Email, true
	})
	body := map[string]any{
		"username":  username,
		"name":      username,
		"email":     handle,
		"type":      "internal",
		"is_active": true,
	}
	// groups are optional: membership is the platform's business, and an agent
	// account belongs to no directory group
	if groupPK != "" {
		body["groups"] = []string{groupPK}
	}
	err := i.call("POST", "/api/v3/core/users/", body, &out)
	if err != nil {
		return "", "", err
	}
	pw := randomPassword()
	pk := pkString(out.PK)
	if err := i.call("POST", "/api/v3/core/users/"+pk+"/set_password/",
		map[string]any{"password": pw}, nil); err != nil {
		return pk, "", err
	}
	return pk, pw, nil
}

// pkString normalises an id that the directory may return as a uuid string or
// as a number.
func pkString(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	return strings.Trim(s, "\"")
}

// InGroup reports whether a user belongs to a group. The detail endpoint
// carries the membership list; the list endpoint does not.
func (i *Identity) InGroup(userPK, groupPK string) (bool, error) {
	var user struct {
		Groups []json.RawMessage `json:"groups"`
	}
	if err := i.call("GET", "/api/v3/core/users/"+url.PathEscape(userPK)+"/", nil, &user); err != nil {
		return false, err
	}
	for _, g := range user.Groups {
		if pkString(g) == groupPK {
			return true, nil
		}
	}
	return false, nil
}

// SetPassword forces the password for an existing user, so the stored password
// always works.
func (i *Identity) SetPassword(pk, password string) error {
	return i.call("POST", "/api/v3/core/users/"+pk+"/set_password/",
		map[string]any{"password": password}, nil)
}

func randomPassword() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n])
}

// UsernameFor picks a server-unique username for a handle. The local part is
// preferred; if it is already taken by a different address, the domain is
// appended, because two people can share a local part across domains.
func UsernameFor(handle string, taken func(string) (string, bool)) string {
	base := strings.Split(handle, "@")[0]
	if email, exists := taken(base); !exists || email == handle {
		return base
	}
	domain := handle[strings.Index(handle, "@")+1:]
	suffix := sha256.Sum256([]byte(domain))
	return base + "-" + hex.EncodeToString(suffix[:])[:6]
}

// ProjectClient is a project's caller identity at the gateway: the client id and
// secret the directory issues to it. The project's agents present this; the
// gateway validates the token it produces; nobody else holds it.
type ProjectClient struct {
	ClientID     string
	ClientSecret string
	// Issuer and JWKSURL are the provider's own announcement, read from its
	// discovery document. The gateway validates tokens against these; nothing
	// composes them, so a different identity provider that serves discovery
	// somewhere else is configured the same way.
	Issuer   string
	JWKSURL  string
	TokenURL string
}

// EnsureProjectClient registers a client-credentials application for a project
// in the directory and returns its credential. It is idempotent: the same
// project gets the same client, so a reconciled project keeps its identity and
// its bucket.
func (i *Identity) EnsureProjectClient(project string) (*ProjectClient, error) {
	slug := "project-" + project
	var app struct {
		Results []struct {
			PK       json.RawMessage `json:"pk"`
			Slug     string          `json:"slug"`
			Provider json.RawMessage `json:"provider"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/core/applications/?search="+url.QueryEscape(slug), nil, &app); err != nil {
		return nil, err
	}
	var appPK, providerPK string
	for _, a := range app.Results {
		// the query string is not an exact filter on every directory: match the
		// slug here, or every project would read another project's application
		// the list projection already carries the provider; the per-application
		// detail endpoint is not reliable, so read what the list gave us
		if a.Slug != slug {
			continue
		}
		appPK = pkString(a.PK)
		providerPK = pkString(a.Provider)
		break
	}
	if appPK == "" || providerPK == "" {
		// a client-credentials provider: no browser flow, a machine talks to it
		var provider struct {
			PK json.RawMessage `json:"pk"`
		}
		flow := i.authorizationFlow()
		invalidation := i.invalidationFlow()
		signingKey, err := i.signingKey(slug)
		if err != nil {
			return nil, err
		}
		if err := i.call("POST", "/api/v3/providers/oauth2/", map[string]any{
			"name":               slug,
			"client_type":        "confidential",
			"signing_key":        signingKey,
			"authorization_flow": flow,
			"invalidation_flow":  invalidation,
			// a machine client is not a browser: the URL is never visited. It
			// is the provider's own origin, which the directory requires.
			"redirect_uris":              []map[string]any{{"matching_mode": "strict", "url": i.BaseURL + "/"}},
			"include_claims_in_id_token": true,
		}, &provider); err != nil {
			return nil, err
		}
		providerPK = pkString(provider.PK)
		if appPK == "" {
			var created struct {
				PK json.RawMessage `json:"pk"`
			}
			if err := i.call("POST", "/api/v3/core/applications/", map[string]any{
				"name":            "Project " + project,
				"slug":            slug,
				"provider":        providerPK,
				"meta_launch_url": "",
			}, &created); err != nil {
				return nil, err
			}
			appPK = pkString(created.PK)
		} else {
			// the application survived its provider (or was created without
			// one): point it at the new provider rather than leaving it
			// unusable, because the slug already exists and cannot be recreated
			if err := i.call("PATCH", "/api/v3/core/applications/"+url.PathEscape(appPK)+"/", map[string]any{
				"provider": providerPK,
			}, nil); err != nil {
				return nil, err
			}
		}
	}
	if providerPK == "" {
		return nil, fmt.Errorf("project %q: no gateway client in the directory", project)
	}

	// the credential lives on the provider the application was created from:
	// a client-credentials client id and secret, issued once and read from there
	var provider struct {
		ClientID     string          `json:"client_id"`
		ClientSecret string          `json:"client_secret"`
		SigningKey   json.RawMessage `json:"signing_key"`
	}
	if err := i.call("GET", "/api/v3/providers/oauth2/"+url.PathEscape(providerPK)+"/", nil, &provider); err != nil {
		return nil, err
	}
	// a provider created without a signing key signs with the client secret and
	// publishes no JWKS for the gateway to validate against; give it one
	if pkString(provider.SigningKey) == "" {
		key, err := i.signingKey(slug)
		if err != nil {
			return nil, err
		}
		if err := i.call("PATCH", "/api/v3/providers/oauth2/"+url.PathEscape(providerPK)+"/", map[string]any{"signing_key": key}, nil); err != nil {
			return nil, err
		}
	}
	if provider.ClientSecret == "" {
		var rotated struct {
			Key string `json:"key"`
		}
		if err := i.call("POST", "/api/v3/providers/oauth2/"+url.PathEscape(providerPK)+"/rotate_secret/", nil, &rotated); err != nil {
			return nil, err
		}
		provider.ClientSecret = rotated.Key
	}
	issuer, jwks, tokenURL, err := i.discover(slug)
	if err != nil {
		return nil, err
	}
	return &ProjectClient{
		ClientID:     provider.ClientID,
		ClientSecret: provider.ClientSecret,
		Issuer:       issuer,
		JWKSURL:      jwks,
		TokenURL:     tokenURL,
	}, nil
}

// discover reads an application's OpenID Connect discovery document: the issuer,
// the JWKS URL to validate its tokens and the token endpoint to obtain one.
// The directory publishes these; the platform does not compose them.
func (i *Identity) discover(slug string) (issuer, jwks, tokenURL string, err error) {
	var doc struct {
		Issuer        string `json:"issuer"`
		JWKSURI       string `json:"jwks_uri"`
		TokenEndpoint string `json:"token_endpoint"`
	}
	path := "/application/o/" + url.PathEscape(slug) + "/.well-known/openid-configuration"
	if err := i.call("GET", path, nil, &doc); err != nil {
		return "", "", "", err
	}
	return doc.Issuer, doc.JWKSURI, doc.TokenEndpoint, nil
}

// signingKey returns a certificate key pair for a provider to sign its tokens
// with. Without one the directory signs with the client secret and publishes no
// key to validate against.
func (i *Identity) signingKey(slug string) (string, error) {
	// the certificate's common name is unique in the directory: reuse the one
	// this project already has rather than generating a second
	var existing struct {
		Results []struct {
			PK   json.RawMessage `json:"pk"`
			Name string          `json:"name"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/crypto/certificatekeypairs/?search="+url.QueryEscape(slug), nil, &existing); err != nil {
		return "", err
	}
	for _, k := range existing.Results {
		if k.Name == slug {
			return pkString(k.PK), nil
		}
	}
	var created struct {
		PK json.RawMessage `json:"pk"`
	}
	if err := i.call("POST", "/api/v3/crypto/certificatekeypairs/generate/", map[string]any{
		"common_name":   slug,
		"validity_days": 3650,
	}, &created); err != nil {
		return "", err
	}
	return pkString(created.PK), nil
}

// authorizationFlow returns the id of the default authorization flow.
func (i *Identity) authorizationFlow() string {
	var res struct {
		Results []struct {
			PK          json.RawMessage `json:"pk"`
			Designation string          `json:"designation"`
			Slug        string          `json:"slug"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/flows/instances/", nil, &res); err != nil {
		return ""
	}
	for _, f := range res.Results {
		if f.Designation == "authorization" && f.Slug == "default-provider-authorization-implicit-consent" {
			return pkString(f.PK)
		}
	}
	for _, f := range res.Results {
		if f.Designation == "authorization" {
			return pkString(f.PK)
		}
	}
	return ""
}

// invalidationFlow returns the id of the default invalidation flow.
func (i *Identity) invalidationFlow() string {
	var res struct {
		Results []struct {
			PK          json.RawMessage `json:"pk"`
			Designation string          `json:"designation"`
		} `json:"results"`
	}
	if err := i.call("GET", "/api/v3/flows/instances/", nil, &res); err != nil {
		return ""
	}
	for _, f := range res.Results {
		if f.Designation == "invalidation" {
			return pkString(f.PK)
		}
	}
	return ""
}
