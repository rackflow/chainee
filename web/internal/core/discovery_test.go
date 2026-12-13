package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The fakes are the point of the port split: discovery is decided in the core, so
// it can be tested without a cluster, a token, or a clock.

type fakeDirectory struct {
	members []Membership
	calls   int
	err     error
}

func (f *fakeDirectory) Members(context.Context) ([]Membership, error) {
	f.calls++
	return f.members, f.err
}

type fakeAuthorizer struct {
	denied map[string]bool // namespace -> cannot read
	calls  int
}

func (f *fakeAuthorizer) CanRead(_ context.Context, _ Session, ns string) (bool, error) {
	f.calls++
	return !f.denied[ns], nil
}

type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

func fixture() (*fakeDirectory, *fakeAuthorizer, *fakeClock, Session) {
	dir := &fakeDirectory{members: []Membership{
		{Namespace: "billing", Email: "mary@example.org"},
		{Namespace: "checkout", Email: "mary@example.org"},
		{Namespace: "checkout", Email: "isham@example.org"},
		{Namespace: "secret-lab", Email: "mary@example.org"},
	}}
	authz := &fakeAuthorizer{denied: map[string]bool{"secret-lab": true}}
	clk := &fakeClock{now: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	return dir, authz, clk, Session{Email: "mary@example.org"}
}

func TestDiscoverKeepsOnlyTheCallersMemberships(t *testing.T) {
	dir, authz, clk, sess := fixture()
	sess.ID = "one"
	got, err := Discover(context.Background(), sess, dir, authz, NewMemoryCache(), clk)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	want := []string{"billing", "checkout"}
	if !equal(got.Projects, want) {
		t.Errorf("projects = %v, want %v", got.Projects, want)
	}
}

// A person in no project must get nothing. This is the test that guards the
// security boundary: the server reads with its own credentials, so an empty answer
// has to come from the filter and never from a missing query.
func TestDiscoverWithNoMembershipReturnsNothing(t *testing.T) {
	dir, authz, clk, _ := fixture()
	got, err := Discover(context.Background(), Session{Email: "nobody@example.org"}, dir, authz, NewMemoryCache(), clk)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got.Projects) != 0 {
		t.Fatalf("projects = %v, want none", got.Projects)
	}
	if len(dir.members) == 0 {
		t.Fatal("the fixture must hold members, or this test proves nothing")
	}
}

// Membership in a namespace the caller cannot read is not membership: the cluster
// is asked, and its answer wins.
func TestDiscoverDropsNamespacesTheCallerCannotRead(t *testing.T) {
	dir, authz, clk, sess := fixture()
	sess.ID = "one"
	got, err := Discover(context.Background(), sess, dir, authz, NewMemoryCache(), clk)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	for _, p := range got.Projects {
		if p == "secret-lab" {
			t.Fatal("a namespace the caller cannot read appeared in the menu")
		}
	}
}

func TestDiscoverAsksTheClusterOncePerNamespace(t *testing.T) {
	dir, authz, clk, sess := fixture()
	sess.ID = "one"
	if _, err := Discover(context.Background(), sess, dir, authz, NewMemoryCache(), clk); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	// mary is in three namespaces and checkout is listed twice; the question is
	// asked once per namespace, so three, not four
	if authz.calls != 3 {
		t.Errorf("authorizer called %d times, want 3", authz.calls)
	}
}

func TestDiscoverCachesForTheWindowAndThenAsksAgain(t *testing.T) {
	dir, authz, clk, sess := fixture()
	sess.ID = "one"
	cache := NewMemoryCache()

	if _, err := Discover(context.Background(), sess, dir, authz, cache, clk); err != nil {
		t.Fatalf("first Discover: %v", err)
	}
	if dir.calls != 1 {
		t.Fatalf("directory called %d times after one discovery, want 1", dir.calls)
	}

	clk.now = clk.now.Add(4 * time.Minute)
	if _, err := Discover(context.Background(), sess, dir, authz, cache, clk); err != nil {
		t.Fatalf("cached Discover: %v", err)
	}
	if dir.calls != 1 {
		t.Errorf("the cache expired early: directory called %d times", dir.calls)
	}

	clk.now = clk.now.Add(2 * time.Minute) // six minutes after the first call
	if _, err := Discover(context.Background(), sess, dir, authz, cache, clk); err != nil {
		t.Fatalf("expired Discover: %v", err)
	}
	if dir.calls != 2 {
		t.Errorf("the cache outlived its window: directory called %d times, want 2", dir.calls)
	}
}

// Two people must not share an answer. A cache keyed by anything but the session
// leaks one person's projects into another's menu.
func TestDiscoverCacheIsPerSession(t *testing.T) {
	dir, authz, clk, marySession := fixture()
	marySession.ID = "first"
	cache := NewMemoryCache()

	if _, err := Discover(context.Background(), marySession, dir, authz, cache, clk); err != nil {
		t.Fatalf("Discover mary: %v", err)
	}
	isham := Session{ID: "second", Email: "isham@example.org"}
	got, err := Discover(context.Background(), isham, dir, authz, cache, clk)
	if err != nil {
		t.Fatalf("Discover isham: %v", err)
	}
	want := []string{"checkout"}
	if !equal(got.Projects, want) {
		t.Errorf("isham projects = %v, want %v", got.Projects, want)
	}
}

func TestDiscoverPropagatesDirectoryFailure(t *testing.T) {
	dir, authz, clk, sess := fixture()
	dir.err = errors.New("the API is unreachable")
	sess.ID = "one"
	if _, err := Discover(context.Background(), sess, dir, authz, NewMemoryCache(), clk); err == nil {
		t.Fatal("a failed read must be an error, not an empty menu")
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// An empty id would make two sessions share the key "discovery:" — which is exactly
// how one person's projects appeared in another's menu. No id, no cache.
func TestDiscoverDoesNotCacheWithoutASessionID(t *testing.T) {
	dir, authz, clk, _ := fixture()
	cache := NewMemoryCache()
	anonymous := Session{Email: "mary@example.org"}

	for i := 0; i < 2; i++ {
		if _, err := Discover(context.Background(), anonymous, dir, authz, cache, clk); err != nil {
			t.Fatalf("Discover: %v", err)
		}
	}
	if dir.calls != 2 {
		t.Errorf("directory called %d times, want 2: a session without an id must not be cached", dir.calls)
	}
}
