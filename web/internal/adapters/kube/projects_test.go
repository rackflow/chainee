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
			"GET " + ns + "members":           `{"items":[{"metadata":{"name":"mary"},"spec":{"principal":{"handle":"mary@example.org"},"role":"maintainer"},"status":{"phase":"Ready"}}]}`,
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
