package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chainee.org/chainee/web/internal/core"
)

type stubSessions struct {
	s  core.Session
	ok bool
}

func (f stubSessions) Current(*http.Request) (core.Session, bool) { return f.s, f.ok }

type stubStore struct {
	projects []core.Project
	created  []core.NewProject
	deleted  []string
	err      error
}

func (f *stubStore) List(context.Context, core.Session, []string) ([]core.Project, error) {
	return f.projects, f.err
}
func (f *stubStore) Create(_ context.Context, _ core.Session, p core.NewProject) error {
	f.created = append(f.created, p)
	return f.err
}
func (f *stubStore) Delete(_ context.Context, _ core.Session, n string) error {
	f.deleted = append(f.deleted, n)
	return f.err
}

func api(signedIn bool, store *stubStore, projects []string) (*API, http.Handler) {
	a := &API{
		Sessions: stubSessions{s: core.Session{Username: "mary", Email: "mary@example.org"}, ok: signedIn},
		Projects: store,
		Discover: func(context.Context, core.Session) (core.Discovery, error) {
			return core.Discovery{Projects: projects}, nil
		},
	}
	return a, a.Handler()
}

func TestUnsignedInIsRefusedEverywhere(t *testing.T) {
	_, h := api(false, &stubStore{}, nil)
	for _, req := range []*http.Request{
		httptest.NewRequest("GET", "/api/me", nil),
		httptest.NewRequest("GET", "/api/projects", nil),
		httptest.NewRequest("POST", "/api/projects", strings.NewReader(`{}`)),
		httptest.NewRequest("DELETE", "/api/projects/billing", nil),
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", req.Method, req.URL.Path, w.Code)
		}
	}
}

func TestMeReportsIdentityAndProjects(t *testing.T) {
	_, h := api(true, &stubStore{}, []string{"billing"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/me", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var got meResponse
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got.Email != "mary@example.org" || len(got.Projects) != 1 || got.Projects[0] != "billing" {
		t.Errorf("got %+v", got)
	}
	if ct := w.Header().Get("Cache-Control"); ct != "private, no-store" {
		t.Errorf("Cache-Control = %q: a person's answer is not for a shared cache", ct)
	}
}

func TestListReturnsAnEmptyArrayNotNull(t *testing.T) {
	_, h := api(true, &stubStore{}, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if body := strings.TrimSpace(w.Body.String()); body != `{"projects":[]}` {
		t.Errorf("body = %s, want an empty array: null is not a list", body)
	}
}

func TestListShowsOnlyWhatThePersonIsIn(t *testing.T) {
	store := &stubStore{projects: []core.Project{{Name: "billing", Phase: "Ready"}}}
	_, h := api(true, store, []string{"billing"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects", nil))

	if !strings.Contains(w.Body.String(), `"billing"`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestCreateValidatesAndReturns201(t *testing.T) {
	store := &stubStore{}
	_, h := api(true, store, nil)
	req := httptest.NewRequest("POST", "/api/projects",
		strings.NewReader(`{"name":"billing","team":"payments","owner":"mary@example.org"}`))
	req.Header.Set("Origin", "http://example.com")
	req.Host = "example.com"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(store.created) != 1 || store.created[0].Name != "billing" {
		t.Errorf("created = %+v", store.created)
	}
}

func TestCreateRefusesABadNameBeforeTheCluster(t *testing.T) {
	store := &stubStore{}
	_, h := api(true, store, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/projects",
		strings.NewReader(`{"name":"Not_A_Name","team":"payments","owner":"a@b.co"}`)))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if len(store.created) != 0 {
		t.Error("nothing may reach the cluster")
	}
}

// A write from another origin is refused: the session cookie is the credential, and
// this is the only CSRF defence the server owns.
func TestCreateRefusesACrossOriginWrite(t *testing.T) {
	store := &stubStore{}
	_, h := api(true, store, nil)
	req := httptest.NewRequest("POST", "/api/projects",
		strings.NewReader(`{"name":"billing","team":"payments","owner":"a@b.co"}`))
	req.Header.Set("Origin", "https://evil.example")
	req.Host = "example.com"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	if len(store.created) != 0 {
		t.Error("a cross-origin write must not reach the cluster")
	}
}

func TestDeleteReturns204AndCallsTheStore(t *testing.T) {
	store := &stubStore{}
	_, h := api(true, store, []string{"billing"})
	req := httptest.NewRequest("DELETE", "/api/projects/billing", nil)
	req.Host = "example.com"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(store.deleted) != 1 || store.deleted[0] != "billing" {
		t.Errorf("deleted = %v", store.deleted)
	}
}

func TestErrorsCarryAStatusFromTheStore(t *testing.T) {
	cases := map[error]int{
		core.ErrExists:    http.StatusConflict,
		core.ErrNotFound:  http.StatusNotFound,
		core.ErrForbidden: http.StatusForbidden,
		core.ErrInvalid:   http.StatusBadRequest,
	}
	for sendErr, want := range cases {
		store := &stubStore{err: sendErr}
		_, h := api(true, store, []string{"billing"})
		req := httptest.NewRequest("DELETE", "/api/projects/billing", nil)
		req.Host = "example.com"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("%v -> %d, want %d", sendErr, w.Code, want)
		}
		if !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%v -> body %s", sendErr, w.Body.String())
		}
	}
}

func TestMethodNotAllowedSaysWhich(t *testing.T) {
	_, h := api(true, &stubStore{}, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("PUT", "/api/projects", nil))

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", w.Code)
	}
	if allow := w.Header().Get("Allow"); allow != "GET, POST" {
		t.Errorf("Allow = %q", allow)
	}
}

// A write changes what the person is in, so the cached discovery that answers their
// menu must be dropped. Without this the project they just created stays invisible
// for the rest of the window, and the feature hides its own effect.
func TestCreateForgetsTheCachedDiscovery(t *testing.T) {
	store := &stubStore{}
	a := &API{
		Sessions: stubSessions{s: core.Session{ID: "s1", Email: "mary@example.org"}, ok: true},
		Projects: store,
		Discover: func(context.Context, core.Session) (core.Discovery, error) {
			return core.Discovery{}, nil
		},
	}
	var forgotten []string
	a.Forget = func(s core.Session) { forgotten = append(forgotten, s.ID) }

	req := httptest.NewRequest("POST", "/api/projects",
		strings.NewReader(`{"name":"billing","team":"payments","owner":"a@b.co"}`))
	req.Host, _ = "example.com", ""
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d", w.Code)
	}
	if len(forgotten) != 1 || forgotten[0] != "s1" {
		t.Errorf("forgotten = %v, want the writer's discovery", forgotten)
	}
}

func TestDeleteForgetsTheCachedDiscovery(t *testing.T) {
	a := &API{
		Sessions: stubSessions{s: core.Session{ID: "s1"}, ok: true},
		Projects: &stubStore{},
		Discover: func(context.Context, core.Session) (core.Discovery, error) { return core.Discovery{}, nil },
	}
	var forgotten int
	a.Forget = func(core.Session) { forgotten++ }

	req := httptest.NewRequest("DELETE", "/api/projects/billing", nil)
	req.Host = "example.com"
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d", w.Code)
	}
	if forgotten != 1 {
		t.Errorf("forgotten %d times, want 1", forgotten)
	}
}

type stubReader struct {
	detail core.ProjectDetail
	err    error
}

func (f stubReader) Get(context.Context, core.Session, string) (core.ProjectDetail, error) {
	return f.detail, f.err
}

func detailAPI(r core.ProjectReader) http.Handler {
	a := &API{
		Sessions: stubSessions{s: core.Session{ID: "s1"}, ok: true},
		Projects: &stubStore{},
		Detail:   r,
		Discover: func(context.Context, core.Session) (core.Discovery, error) { return core.Discovery{}, nil },
	}
	return a.Handler()
}

func TestGetProjectReturnsWhatItHolds(t *testing.T) {
	h := detailAPI(stubReader{detail: core.ProjectDetail{
		Project: core.Project{Name: "billing", Phase: "Ready"},
		Members: []core.MemberRow{{Name: "mary", Handle: "mary@example.org", Role: "maintainer", Phase: "Ready"}},
		Agents:  []core.AgentRow{{Name: "billing-lead", Template: "code-worker", Harness: "standard", Phase: "Ready"}},
	}})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects/billing", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{`"billing"`, `"mary@example.org"`, `"billing-lead"`, `"members"`, `"agents"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
}

func TestGetProjectReportsNotFound(t *testing.T) {
	h := detailAPI(stubReader{err: core.ErrNotFound})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects/missing", nil))

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestGetProjectRefusesAnImpossibleName(t *testing.T) {
	h := detailAPI(stubReader{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects/NOT_A_NAME", nil))

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestProjectRouteRejectsOtherMethods(t *testing.T) {
	h := detailAPI(stubReader{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("PUT", "/api/projects/billing", nil))

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", w.Code)
	}
	if allow := w.Header().Get("Allow"); allow != "GET, DELETE" {
		t.Errorf("Allow = %q", allow)
	}
}

// The console adds no policy of its own: a person the cluster refuses is refused
// here, and told so, without the console deciding anything.
func TestGetProjectIsForbiddenWhenTheClusterSaysSo(t *testing.T) {
	h := detailAPI(stubReader{err: core.ErrForbidden})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects/protonphoton", nil))

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}
}
