package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chainee.org/chainee/web/internal/core"
)

type stubEditor struct {
	events     []core.AuditEvent
	members    []core.Member
	repos      []core.Repository
	agents     []core.Agent
	budgets    []core.Budget
	roles      []string
	deleted    []string
	err        error
	memberName string
}

// Append records what the console writes, so a test can assert attribution.
func (f *stubEditor) Append(_ context.Context, _ core.Session, _ string, e core.AuditEvent) error {
	f.events = append(f.events, e)
	return nil
}

func (f *stubEditor) CreateMember(_ context.Context, _ core.Session, _ string, m core.Member) (string, error) {
	f.members = append(f.members, m)
	name := f.memberName
	if name == "" {
		name = m.Name
	}
	return name, f.err
}
func (f *stubEditor) SetMemberRole(_ context.Context, _ core.Session, _, name, role string) (string, error) {
	f.roles = append(f.roles, name+"="+role)
	return name, f.err
}
func (f *stubEditor) CreateRepository(_ context.Context, _ core.Session, _ string, r core.Repository) error {
	f.repos = append(f.repos, r)
	return f.err
}
func (f *stubEditor) CreateAgent(_ context.Context, _ core.Session, _ string, a core.Agent) error {
	f.agents = append(f.agents, a)
	return f.err
}
func (f *stubEditor) CreateBudget(_ context.Context, _ core.Session, _ string, b core.Budget) error {
	f.budgets = append(f.budgets, b)
	return f.err
}
func (f *stubEditor) SetBudget(context.Context, core.Session, string, string, *int64, string) error {
	return f.err
}
func (f *stubEditor) DeleteObject(_ context.Context, _ core.Session, project, kind, name string) error {
	f.deleted = append(f.deleted, project+"/"+kind+"/"+name)
	return f.err
}

func adminAPI(e *stubEditor) http.Handler {
	a := &API{
		Sessions: stubSessions{s: core.Session{ID: "s1", Email: "mary@example.org"}, ok: true},
		Projects: &stubStore{},
		Editor:   e,
		Discover: func(context.Context, core.Session) (core.Discovery, error) { return core.Discovery{}, nil },
		Catalog:  func(context.Context) (core.Catalog, error) { return core.Catalog{}, nil },
	}
	return a.Handler()
}

func write(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "console.example.org"
	req.Header.Set("Origin", "https://console.example.org")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestAddMemberAnswersWithTheMember(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/members", `{"handle":"mary.jane@example.org","role":"maintainer"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(e.members) != 1 || e.members[0].Handle != "mary.jane@example.org" {
		t.Errorf("members = %+v", e.members)
	}
	if !strings.Contains(w.Body.String(), `"name":"mary-jane"`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestAddMemberRefusesABadHandle(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/members", `{"handle":"mary","role":"developer"}`)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
	if len(e.members) != 0 {
		t.Error("a bad handle reached the cluster")
	}
}

func TestChangeMemberRole(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "PATCH", "/api/projects/billing/members/mary", `{"role":"developer"}`)
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(e.roles) != 1 || e.roles[0] != "mary=developer" {
		t.Errorf("roles = %v", e.roles)
	}
}

func TestRemoveMember(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "DELETE", "/api/projects/billing/members/mary", "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d", w.Code)
	}
	if len(e.deleted) != 1 || e.deleted[0] != "billing/members/mary" {
		t.Errorf("deleted = %v", e.deleted)
	}
}

func TestAddRepository(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/repositories", `{"name":"api","mode":"work","url":"https://forge.example.org/x/api.git"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(e.repos) != 1 || e.repos[0].URL != "https://forge.example.org/x/api.git" {
		t.Errorf("repos = %+v", e.repos)
	}
}

func TestAddAgent(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/agents", `{"name":"lead","template":"code-worker","harness":"standard","capabilities":["read-namespace"]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(e.agents) != 1 || e.agents[0].Template != "code-worker" {
		t.Errorf("agents = %+v", e.agents)
	}
}

func TestAddBudget(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/budgets", `{"name":"weekly","amount":200000,"policy":"block"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(e.budgets) != 1 || e.budgets[0].Amount == nil || *e.budgets[0].Amount != 200000 {
		t.Errorf("budgets = %+v", e.budgets)
	}
}

func TestRemoveBudget(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "DELETE", "/api/projects/billing/budgets/weekly", "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d", w.Code)
	}
	if len(e.deleted) != 1 || e.deleted[0] != "billing/budgets/weekly" {
		t.Errorf("deleted = %v", e.deleted)
	}
}

// The console deletes four kinds. Namespaces are not one of them: deleting one takes
// every agent, clone and volume with it, and that is the operator's job or nobody's.
func TestOnlyFourKindsCanBeDeleted(t *testing.T) {
	e := &stubEditor{}
	for _, kind := range []string{"namespaces", "secrets", "projects"} {
		w := write(t, adminAPI(e), "DELETE", "/api/projects/billing/"+kind+"/x", "")
		if w.Code == http.StatusNoContent {
			t.Errorf("%s was deleted", kind)
		}
	}
	if len(e.deleted) != 0 {
		t.Errorf("deleted = %v", e.deleted)
	}
}

func TestUnknownKindIs404(t *testing.T) {
	e := &stubEditor{}
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/widgets", `{}`)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestTheClusterRefusalIsTheConsoleRefusal(t *testing.T) {
	e := &stubEditor{err: core.ErrForbidden}
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/members", `{"handle":"mary@example.org","role":"developer"}`)
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}
}

func TestWritesFromAnotherOriginAreRefused(t *testing.T) {
	e := &stubEditor{}
	req := httptest.NewRequest("POST", "/api/projects/billing/members", strings.NewReader(`{"handle":"m@e.org","role":"developer"}`))
	req.Host = "console.example.org"
	req.Header.Set("Origin", "https://elsewhere.example")
	w := httptest.NewRecorder()
	adminAPI(e).ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}
	if len(e.members) != 0 {
		t.Error("a cross-origin write reached the cluster")
	}
}

func TestTheBodyIsBounded(t *testing.T) {
	e := &stubEditor{}
	huge := `{"handle":"` + strings.Repeat("a", 20<<10) + `@e.org","role":"developer"}`
	w := write(t, adminAPI(e), "POST", "/api/projects/billing/members", huge)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for a body over the cap", w.Code)
	}
}

func TestCatalogOffersTemplatesAndHarnesses(t *testing.T) {
	a := &API{
		Sessions: stubSessions{s: core.Session{}, ok: true},
		Projects: &stubStore{},
		Discover: func(context.Context, core.Session) (core.Discovery, error) { return core.Discovery{}, nil },
		Catalog: func(context.Context) (core.Catalog, error) {
			return core.Catalog{
				Templates: []core.CatalogEntry{{Name: "code-worker", Detail: "a model"}},
				Harnesses: []core.CatalogEntry{{Name: "standard", Detail: "shell"}},
			}, nil
		},
	}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/catalog", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	for _, want := range []string{"code-worker", "standard"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("body lacks %s: %s", want, w.Body.String())
		}
	}
}

func TestOverviewAnswersWithOneCall(t *testing.T) {
	a := &API{
		Sessions: stubSessions{s: core.Session{Email: "mary@example.org"}, ok: true},
		Projects: &stubStore{},
		Detail: stubReader{detail: core.ProjectDetail{
			Project: core.Project{Name: "billing", Team: "payments", Phase: "Ready"},
			Agents:  []core.AgentRow{{Name: "lead", Phase: "Error", Message: "pod will not start"}},
		}},
		Discover: func(context.Context, core.Session) (core.Discovery, error) {
			return core.Discovery{Projects: []string{"billing"}}, nil
		},
	}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/overview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{`"billing"`, `"pod will not start"`, `"attention"`, `"projects"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
}

// The agent page's contract: a GET of one agent, a PATCH of its own layers.
func TestAgentSpecsRoundTrip(t *testing.T) {
	stub := &stubAgentEditor{agent: core.AgentDetail{Name: "discuss", Specs: []core.SpecRef{}}}
	a := &API{
		Sessions: stubSessions{s: core.Session{Email: "mary@example.org"}, ok: true},
		Specs:    stub,
		Audit:    stub,
	}

	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/projects/billing/agents/discuss", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET: %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"name":"discuss"`) {
		t.Fatalf("body: %s", w.Body.String())
	}

	w = httptest.NewRecorder()
	// httptest.NewRequest sets Host to the target's, so the origin must match it
	patch := httptest.NewRequest("PATCH", "https://console.example.org/api/projects/billing/agents/discuss/specs",
		strings.NewReader(`{"specs":[{"layer":"framework","url":"ssh://git@forge/specs.git","path":"frameworks/nano"}]}`))
	patch.Header.Set("Origin", "https://console.example.org")
	a.Handler().ServeHTTP(w, patch)
	if w.Code != http.StatusOK {
		t.Fatalf("PATCH: %d, want 200: %s", w.Code, w.Body.String())
	}
	if len(stub.sent) != 1 || stub.sent[0].Layer != "framework" {
		t.Fatalf("the store got %+v, wanted the whole list", stub.sent)
	}

	// a cross-origin PATCH is refused before the cluster sees it
	stub.sent = nil
	w = httptest.NewRecorder()
	patch = httptest.NewRequest("PATCH", "/api/projects/billing/agents/discuss/specs",
		strings.NewReader(`{"specs":[]}`))
	patch.Header.Set("Origin", "https://evil.example.org")
	a.Handler().ServeHTTP(w, patch)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin PATCH: %d, want 403", w.Code)
	}
	if stub.sent != nil {
		t.Error("a cross-origin write reached the cluster")
	}
}

type stubAgentEditor struct {
	agent core.AgentDetail
	sent  []core.SpecRef
}

func (s *stubAgentEditor) Append(_ context.Context, _ core.Session, _ string, e core.AuditEvent) error {
	return nil
}

func (s *stubAgentEditor) GetAgent(_ context.Context, _ core.Session, _ string, _ string) (core.AgentDetail, error) {
	return s.agent, nil
}
func (s *stubAgentEditor) SetAgentSpecs(_ context.Context, _ core.Session, _ string, _ string, specs []core.SpecRef) error {
	s.sent = specs
	return nil
}
func (s *stubAgentEditor) Events(_ context.Context, _ core.Session, _ string) (core.Audit, error) {
	return core.Audit{Events: []core.AuditEvent{}}, nil
}

func (f *stubEditor) SetBudgetFull(ctx context.Context, s core.Session, project, name string, amount *int64, policy, unit string, weekly, monthly, yearly *float64) error {
	return nil
}
