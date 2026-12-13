package kube

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chainee.org/chainee/web/internal/core"
)

// fakeAPI stands in for the API server. The adapter is thin, so the tests are about
// two things only: which token goes out, and what comes back.
func fakeAPI(t *testing.T, membersJSON string, allowed map[string]bool) (*httptest.Server, *[]string) {
	t.Helper()
	var seenTokens []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenTokens = append(seenTokens, r.Header.Get("Authorization"))
		switch {
		case r.Method == "GET" && r.URL.Path == "/apis/factory.chainee.org/v1/members":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(membersJSON))
		case r.Method == "POST" && r.URL.Path == "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews":
			var review struct {
				Spec struct {
					ResourceAttributes struct {
						Namespace string `json:"namespace"`
					} `json:"resourceAttributes"`
				} `json:"spec"`
			}
			_ = json.NewDecoder(r.Body).Decode(&review)
			ok := allowed[review.Spec.ResourceAttributes.Namespace]
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":{"allowed":` + boolStr(ok) + `}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &seenTokens
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

const membersFixture = `{"items":[
 {"metadata":{"namespace":"billing"},"spec":{"principal":{"handle":"mary@example.org"}}},
 {"metadata":{"namespace":"checkout"},"spec":{"principal":{"handle":"isham@example.org"}}},
 {"metadata":{"namespace":"secret-lab"},"spec":{"principal":{"handle":"mary@example.org"}}}
]}`

func TestMembersParsesNamespacesAndEmails(t *testing.T) {
	srv, _ := fakeAPI(t, membersFixture, nil)
	c := New(srv.URL, "server-token", srv.Client())

	got, err := c.Members(context.Background())
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d members, want 3", len(got))
	}
	if got[0] != (core.Membership{Namespace: "billing", Email: "mary@example.org"}) {
		t.Errorf("first member = %+v", got[0])
	}
}

// The directory read is the server's, not the person's: it must use the service
// account token whatever the session holds.
func TestMembersUsesTheServerToken(t *testing.T) {
	srv, tokens := fakeAPI(t, membersFixture, nil)
	c := New(srv.URL, "server-token", srv.Client())

	if _, err := c.Members(context.Background()); err != nil {
		t.Fatalf("Members: %v", err)
	}
	if len(*tokens) == 0 || (*tokens)[0] != "Bearer server-token" {
		t.Fatalf("tokens sent = %v, want the server token", *tokens)
	}
}

// The authorisation question is the person's, and their token must be the one sent.
// Sending the server's here would answer "yes" to everything.
func TestCanReadAsksWithTheUsersToken(t *testing.T) {
	srv, tokens := fakeAPI(t, "", map[string]bool{"billing": true})
	c := New(srv.URL, "server-token", srv.Client())

	sess := core.Session{ID: "s1", Email: "mary@example.org", AccessToken: "user-token"}
	ok, err := c.CanRead(context.Background(), sess, "billing")
	if err != nil {
		t.Fatalf("CanRead: %v", err)
	}
	if !ok {
		t.Error("billing should be readable")
	}
	if (*tokens)[0] != "Bearer user-token" {
		t.Errorf("sent %q, want the user's token", (*tokens)[0])
	}
}

func TestCanReadReportsADenial(t *testing.T) {
	srv, _ := fakeAPI(t, "", map[string]bool{"billing": false})
	c := New(srv.URL, "server-token", srv.Client())

	ok, err := c.CanRead(context.Background(), core.Session{AccessToken: "u"}, "billing")
	if err != nil {
		t.Fatalf("CanRead: %v", err)
	}
	if ok {
		t.Error("a denial must come back as false, not as an error")
	}
}

// An API error is not a denial. Treating "could not ask" as "no" hides an outage;
// treating it as "yes" would show what may not be shown. It has to be an error.
func TestCanReadReportsTransportFailureAsAnError(t *testing.T) {
	srv, _ := fakeAPI(t, "", nil)
	c := New(srv.URL, "server-token", srv.Client())
	srv.Close() // now unreachable

	if _, err := c.CanRead(context.Background(), core.Session{AccessToken: "u"}, "billing"); err == nil {
		t.Fatal("an unreachable API must be an error, not a false")
	}
}

func TestMembersReportsServerErrorAsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"forbidden"}`, http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "server-token", srv.Client())

	if _, err := c.Members(context.Background()); err == nil {
		t.Fatal("a 403 from the directory must be an error")
	}
}
