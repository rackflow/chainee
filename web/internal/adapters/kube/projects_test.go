package kube

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chainee.org/chainee/web/internal/core"
)

// recorder is an API server that remembers what was sent, so the tests can assert on
// the sequence of calls rather than only on the reply.
type recorder struct {
	calls []struct {
		Method, Path, Token, Body string
	}
	status map[string]int // "METHOD path" -> status
	reply  map[string]string
}

func (r *recorder) handler(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		key := req.Method + " " + req.URL.Path
		r.calls = append(r.calls, struct{ Method, Path, Token, Body string }{
			req.Method, req.URL.Path, req.Header.Get("Authorization"), string(b)})
		if code, ok := r.status[key]; ok && code != 0 {
			w.WriteHeader(code)
			msg := r.reply[key]
			if msg == "" {
				msg = `{"message":"from the API"}`
			}
			_, _ = w.Write([]byte(msg))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(r.reply[key]))
	}
}

func (r *recorder) paths() []string {
	out := make([]string, 0, len(r.calls))
	for _, c := range r.calls {
		out = append(out, c.Method+" "+c.Path)
	}
	return out
}

func TestCreateMakesTheNamespaceThenTheProject(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	err := c.Create(context.Background(), core.Session{AccessToken: "user"}, core.NewProject{
		Name: "billing", Team: "payments", Owner: "mary@example.org"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// three objects, in this order: without the Member the creator would not see
	// the project they just made
	want := []string{
		"POST /api/v1/namespaces",
		"POST /apis/factory.chainee.org/v1/namespaces/billing/projects",
		"POST /apis/factory.chainee.org/v1/namespaces/billing/members",
	}
	got := rec.paths()
	if len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("calls = %v, want %v", got, want)
		}
	}
	for _, call := range rec.calls {
		if call.Token != "Bearer user" {
			t.Errorf("%s sent %q, want the person's token", call.Path, call.Token)
		}
	}
	var ns, project map[string]any
	_ = json.Unmarshal([]byte(rec.calls[0].Body), &ns)
	if ns["kind"] != "Namespace" {
		t.Errorf("first body is %v", ns["kind"])
	}
	_ = json.Unmarshal([]byte(rec.calls[1].Body), &project)
	spec, _ := project["spec"].(map[string]any)
	if spec["team"] != "payments" {
		t.Errorf("project spec = %v", spec)
	}
	owner, _ := spec["owner"].(map[string]any)
	if owner["handle"] != "mary@example.org" || owner["type"] != "human" {
		t.Errorf("owner = %v", owner)
	}
	var member map[string]any
	_ = json.Unmarshal([]byte(rec.calls[2].Body), &member)
	mspec, _ := member["spec"].(map[string]any)
	if mspec["role"] != "maintainer" {
		t.Errorf("member spec = %v", mspec)
	}
	mowner, _ := mspec["principal"].(map[string]any)
	if mowner["handle"] != "mary@example.org" {
		t.Errorf("member principal = %v", mowner)
	}
}

// A namespace that was made but whose project failed must not be left behind: it
// would block the retry with "already exists" and nobody would know why.
func TestCreateUndoesTheNamespaceWhenTheProjectFails(t *testing.T) {
	rec := &recorder{
		status: map[string]int{"POST /apis/factory.chainee.org/v1/namespaces/billing/projects": 500},
		reply:  map[string]string{},
	}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	err := c.Create(context.Background(), core.Session{AccessToken: "u"}, core.NewProject{
		Name: "billing", Team: "payments", Owner: "a@b.co"})
	if err == nil {
		t.Fatal("a failed project must be an error")
	}
	last := rec.paths()[len(rec.paths())-1]
	if last != "DELETE /api/v1/namespaces/billing" {
		t.Errorf("last call = %q, want the namespace cleaned up", last)
	}
}

func TestCreateReportsAnExistingNamespace(t *testing.T) {
	rec := &recorder{
		status: map[string]int{"POST /api/v1/namespaces": 409},
		reply:  map[string]string{"POST /api/v1/namespaces": `{"message":"namespaces \"billing\" already exists"}`},
	}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	err := c.Create(context.Background(), core.Session{AccessToken: "u"}, core.NewProject{
		Name: "billing", Team: "t", Owner: "a@b.co"})
	if !errors.Is(err, core.ErrExists) {
		t.Fatalf("error = %v, want ErrExists", err)
	}
	if len(rec.calls) != 1 {
		t.Errorf("calls = %v: nothing may follow a refusal", rec.paths())
	}
}

func TestListReadsOneProjectPerNamespace(t *testing.T) {
	rec := &recorder{
		reply: map[string]string{
			"GET /apis/factory.chainee.org/v1/namespaces/billing/projects/billing": `{"metadata":{"name":"billing"},"spec":{"team":"payments","owner":{"handle":"m@e.org"}},"status":{"phase":"Ready"}}`,
			"GET /apis/factory.chainee.org/v1/namespaces/gamma/projects/gamma":     `{"metadata":{"name":"gamma"},"spec":{"team":"g","owner":{"handle":"s@e.org"}},"status":{"phase":"Pending","message":"no members yet"}}`,
		},
		status: map[string]int{},
	}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	got, err := c.List(context.Background(), core.Session{AccessToken: "u"}, []string{"billing", "gamma"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d projects, want 2", len(got))
	}
	if got[0].Team != "payments" || got[0].Phase != "Ready" {
		t.Errorf("billing = %+v", got[0])
	}
	if got[1].Message != "no members yet" {
		t.Errorf("gamma = %+v", got[1])
	}
}

// A namespace whose project is gone is not an error: it is a namespace in the middle
// of being cleaned up, and the list should show the rest.
func TestListSkipsANamespaceWithoutAProject(t *testing.T) {
	rec := &recorder{
		status: map[string]int{"GET /apis/factory.chainee.org/v1/namespaces/gone/projects/gone": 404},
		reply: map[string]string{
			"GET /apis/factory.chainee.org/v1/namespaces/kept/projects/kept": `{"metadata":{"name":"kept"},"spec":{"team":"t"},"status":{"phase":"Ready"}}`,
		},
	}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	got, err := c.List(context.Background(), core.Session{AccessToken: "u"}, []string{"gone", "kept"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].Name != "kept" {
		t.Errorf("got %+v, want only kept", got)
	}
}

func TestDeleteRemovesOnlyTheProjectObject(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	if err := c.Delete(context.Background(), core.Session{AccessToken: "u"}, "billing"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got := rec.paths()
	if len(got) != 1 {
		t.Fatalf("calls = %v, want exactly one", got)
	}
	if !strings.HasSuffix(got[0], "/namespaces/billing/projects/billing") {
		t.Errorf("deleted %q, want the project object", got[0])
	}
}

func TestDeleteReportsAMissingProject(t *testing.T) {
	rec := &recorder{status: map[string]int{
		"DELETE /apis/factory.chainee.org/v1/namespaces/billing/projects/billing": 404,
	}, reply: map[string]string{}}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	if err := c.Delete(context.Background(), core.Session{AccessToken: "u"}, "billing"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestGetReadsTheProjectAndEveryKindInIt(t *testing.T) {
	ns := "/apis/factory.chainee.org/v1/namespaces/billing/"
	rec := &recorder{
		status: map[string]int{},
		reply: map[string]string{
			"GET " + ns + "projects/billing":  `{"metadata":{"name":"billing"},"spec":{"team":"payments","owner":{"handle":"m@e.org"}},"status":{"phase":"Ready"}}`,
			"GET " + ns + "members":           `{"items":[{"metadata":{"name":"mary"},"spec":{"principal":{"handle":"mary@example.org"},"role":"maintainer"},"status":{"phase":"Pending","message":"awaiting first single-sign-on login by mary"}}]}`,
			"GET " + ns + "repositories":      `{"items":[{"metadata":{"name":"api"},"spec":{"mode":"work"},"status":{"fullName":"billing/api","upstream":"https://forge/x.git","phase":"Ready"}}]}`,
			"GET " + ns + "agents":            `{"items":[{"metadata":{"name":"billing-lead"},"spec":{"template":"code-worker","harness":"standard"},"status":{"phase":"Ready","revision":"abc123","sshPort":31111}}]}`,
			"GET " + ns + "rooms":             `{"items":[{"metadata":{"name":"billing-general"},"status":{"alias":"#billing:example.org","phase":"Ready","invited":["@a","@b"]}}]}`,
			"GET " + ns + "agentcapabilities": `{"items":[{"metadata":{"name":"read-namespace"},"status":{"phase":"Ready","hash":"deadbeef"}}]}`,
		},
	}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	got, err := c.Get(context.Background(), core.Session{AccessToken: "u"}, "billing")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Project.Team != "payments" || got.Project.Phase != "Ready" {
		t.Errorf("project = %+v", got.Project)
	}
	if len(got.Members) != 1 || got.Members[0].Handle != "mary@example.org" {
		t.Errorf("members = %+v", got.Members)
	}
	// a member who is not ready is a person who has not signed in yet, and the reason
	// is the only useful thing on that row
	if !strings.Contains(got.Members[0].Message, "awaiting first single-sign-on") {
		t.Errorf("member message = %q", got.Members[0].Message)
	}
	if len(got.Repositories) != 1 || got.Repositories[0].Upstream != "https://forge/x.git" {
		t.Errorf("repositories = %+v", got.Repositories)
	}
	if len(got.Agents) != 1 || got.Agents[0].SSHPort != 31111 || got.Agents[0].Revision != "abc123" {
		t.Errorf("agents = %+v", got.Agents)
	}
	if len(got.Rooms) != 1 || got.Rooms[0].Invited != 2 {
		t.Errorf("rooms = %+v", got.Rooms)
	}
	if len(got.Capabilities) != 1 || got.Capabilities[0].Hash != "deadbeef" {
		t.Errorf("capabilities = %+v", got.Capabilities)
	}
	for _, call := range rec.calls {
		if call.Token != "Bearer u" {
			t.Errorf("%s was read as %q, not as the person", call.Path, call.Token)
		}
	}
}

func TestGetReportsAMissingProject(t *testing.T) {
	rec := &recorder{status: map[string]int{
		"GET /apis/factory.chainee.org/v1/namespaces/billing/projects/billing": 404,
	}, reply: map[string]string{}}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	c := New(srv.URL, "server", srv.Client())

	if _, err := c.Get(context.Background(), core.Session{AccessToken: "u"}, "billing"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

// ---- writes --------------------------------------------------------------

func newAdminClient(t *testing.T, rec *recorder) *Client {
	t.Helper()
	srv := httptest.NewServer(rec.handler(t))
	t.Cleanup(srv.Close)
	return New(srv.URL, "server", srv.Client())
}

func TestCreateMemberWritesTheHandleAndTheRole(t *testing.T) {
	rec := &recorder{
		status: map[string]int{},
		reply:  map[string]string{"POST /apis/factory.chainee.org/v1/namespaces/billing/members": `{"metadata":{"name":"mary-jane"}}`},
	}
	c := newAdminClient(t, rec)
	name, err := c.CreateMember(context.Background(), core.Session{AccessToken: "u"}, "billing",
		core.Member{Name: "mary-jane", Handle: "mary.jane@example.org", Role: "maintainer"})
	if err != nil {
		t.Fatalf("CreateMember: %v", err)
	}
	if name != "mary-jane" {
		t.Errorf("name = %q, want what the cluster answered", name)
	}
	call := rec.calls[len(rec.calls)-1]
	if call.Token != "Bearer u" {
		t.Errorf("written as %q, not as the person", call.Token)
	}
	for _, want := range []string{`"handle":"mary.jane@example.org"`, `"role":"maintainer"`, `"kind":"Member"`} {
		if !strings.Contains(call.Body, want) {
			t.Errorf("body lacks %s: %s", want, call.Body)
		}
	}
}

// Two people can share a local part across domains. The second one must not be told
// "already exists": they are a different person, and the object name is only where
// they live.
func TestCreateMemberTakesTheNextFreeName(t *testing.T) {
	rec := &recorder{
		status: map[string]int{
			"POST /apis/factory.chainee.org/v1/namespaces/billing/members": 409,
		},
		reply: map[string]string{
			// the first answer is a conflict for every call; the recorder cannot vary
			// per attempt, so the name is checked on the body of the first retry below
		},
	}
	c := newAdminClient(t, rec)
	if _, err := c.CreateMember(context.Background(), core.Session{AccessToken: "u"}, "billing",
		core.Member{Name: "mary", Handle: "mary@a.org", Role: "developer"}); err == nil {
		t.Error("a name that stays taken must be reported, not silently looped")
	}
	if len(rec.calls) < 2 {
		t.Fatalf("only %d calls: no retry was attempted", len(rec.calls))
	}
	if !strings.Contains(rec.calls[1].Body, `"name":"mary-2"`) {
		t.Errorf("retry body = %s", rec.calls[1].Body)
	}
}

func TestSetMemberRoleReadsThenWrites(t *testing.T) {
	rec := &recorder{
		status: map[string]int{},
		reply: map[string]string{
			"GET /apis/factory.chainee.org/v1/namespaces/billing/members/mary": `{"apiVersion":"factory.chainee.org/v1","kind":"Member","metadata":{"name":"mary","namespace":"billing","resourceVersion":"7"},"spec":{"principal":{"handle":"mary@example.org"},"role":"maintainer"}}`,
		},
	}
	c := newAdminClient(t, rec)
	if _, err := c.SetMemberRole(context.Background(), core.Session{AccessToken: "u"}, "billing", "mary", "developer"); err != nil {
		t.Fatalf("SetMemberRole: %v", err)
	}
	if len(rec.calls) != 2 || rec.calls[0].Method != "GET" || rec.calls[1].Method != "PUT" {
		t.Fatalf("calls = %v", rec.calls)
	}
	put := rec.calls[1].Body
	// the handle survives the role change: only the role was meant to change
	if !strings.Contains(put, `"handle":"mary@example.org"`) {
		t.Errorf("the principal was dropped: %s", put)
	}
	if !strings.Contains(put, `"role":"developer"`) {
		t.Errorf("the role was not changed: %s", put)
	}
	if !strings.Contains(put, `"resourceVersion":"7"`) {
		t.Errorf("no resourceVersion: the write would be refused as stale: %s", put)
	}
}

func TestCreateRepositoryOmitsAnEmptyURL(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	c := newAdminClient(t, rec)
	if err := c.CreateRepository(context.Background(), core.Session{AccessToken: "u"}, "billing",
		core.Repository{Name: "api", Mode: "work"}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	body := rec.calls[len(rec.calls)-1].Body
	if strings.Contains(body, `"url"`) {
		t.Errorf("an empty url was written as a field: %s", body)
	}
	if !strings.Contains(body, `"mode":"work"`) {
		t.Errorf("body = %s", body)
	}
}

func TestCreateAgentWritesItsCapabilities(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	c := newAdminClient(t, rec)
	err := c.CreateAgent(context.Background(), core.Session{AccessToken: "u"}, "billing",
		core.Agent{Name: "lead", Template: "code-worker", Harness: "standard", Capabilities: []string{"read-namespace"}})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	body := rec.calls[len(rec.calls)-1].Body
	for _, want := range []string{`"template":"code-worker"`, `"harness":"standard"`, `"capabilities":["read-namespace"]`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
}

func TestCreateBudgetOmitsAnUnlimitedAmount(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	c := newAdminClient(t, rec)
	if err := c.CreateBudget(context.Background(), core.Session{AccessToken: "u"}, "billing",
		core.Budget{Name: "weekly", Policy: "alert"}); err != nil {
		t.Fatalf("CreateBudget: %v", err)
	}
	body := rec.calls[len(rec.calls)-1].Body
	if strings.Contains(body, `"amount"`) {
		t.Errorf("unlimited was written as a number, which would be a limit: %s", body)
	}
}

func TestCreateBudgetKeepsAZero(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	c := newAdminClient(t, rec)
	zero := int64(0)
	if err := c.CreateBudget(context.Background(), core.Session{AccessToken: "u"}, "billing",
		core.Budget{Name: "weekly", Amount: &zero, Policy: "block"}); err != nil {
		t.Fatalf("CreateBudget: %v", err)
	}
	if body := rec.calls[len(rec.calls)-1].Body; !strings.Contains(body, `"amount":0`) {
		t.Errorf("zero was dropped, which reads as unlimited: %s", body)
	}
}

func TestDeleteObjectNamesTheKindAndTheName(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	c := newAdminClient(t, rec)
	if err := c.DeleteObject(context.Background(), core.Session{AccessToken: "u"}, "billing", "agents", "lead"); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	call := rec.calls[len(rec.calls)-1]
	if call.Method != "DELETE" || call.Path != "/apis/factory.chainee.org/v1/namespaces/billing/agents/lead" {
		t.Errorf("call = %s %s", call.Method, call.Path)
	}
}

func TestGetKeepsAnAbsentAmountAbsent(t *testing.T) {
	ns := "/apis/factory.chainee.org/v1/namespaces/billing/"
	rec := &recorder{status: map[string]int{}, reply: map[string]string{
		"GET " + ns + "projects/billing": `{"metadata":{"name":"billing"},"spec":{"team":"t","owner":{"handle":"a@b.co"}},"status":{"phase":"Ready"}}`,
		"GET " + ns + "budgets": `{"items":[
			{"metadata":{"name":"unlimited"},"spec":{"policy":"alert"},"status":{"phase":"Ready","consumption":0}},
			{"metadata":{"name":"stopped"},"spec":{"amount":0,"policy":"block"},"status":{"phase":"Ready","consumption":0}}]}`,
	}}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()

	detail, err := New(srv.URL, "server", srv.Client()).Get(context.Background(), core.Session{AccessToken: "u"}, "billing")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(detail.Budgets) != 2 {
		t.Fatalf("budgets = %+v", detail.Budgets)
	}
	if detail.Budgets[0].Amount != nil {
		t.Error("unlimited became a number, which is a limit")
	}
	if detail.Budgets[1].Amount == nil || *detail.Budgets[1].Amount != 0 {
		t.Error("zero was lost, which would unblock a project somebody meant to stop")
	}
}

// A Member's principal needs its type, and the console only ever adds people. Sending
// a principal without one is refused by the cluster with a 422 that says "type:
// Required value" — a message about a field the console never meant to leave out.
func TestCreateMemberSaysThePrincipalIsHuman(t *testing.T) {
	rec := &recorder{status: map[string]int{}, reply: map[string]string{}}
	c := newAdminClient(t, rec)
	if _, err := c.CreateMember(context.Background(), core.Session{AccessToken: "u"}, "billing",
		core.Member{Name: "sam", Handle: "sam@example.org", Role: "developer"}); err != nil {
		t.Fatalf("CreateMember: %v", err)
	}
	if body := rec.calls[len(rec.calls)-1].Body; !strings.Contains(body, `"type":"human"`) {
		t.Errorf("the principal has no type: %s", body)
	}
}
