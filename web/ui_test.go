package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newTestServer builds the smallest server that can serve the front end.
func newTestServer(t *testing.T) (*server, string) {
	t.Helper()
	root := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "the list")
	write("200.html", "the app shell")
	write("404.html", "not here")

	s := &server{
		cfg:      config{UIRoot: root},
		sessions: map[string]*session{"c1": {ID: "c1", ExpiresAt: time.Now().Add(time.Hour)}},
	}
	return s, root
}

func get(s *server, path string, signedIn bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	if signedIn {
		r.AddCookie(&http.Cookie{Name: "console", Value: "c1"})
	}
	w := httptest.NewRecorder()
	s.ui(w, r)
	return w
}

func TestUIWithoutASessionIsTheSplash(t *testing.T) {
	s, _ := newTestServer(t)
	w := get(s, "/", false)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Body.String() == "the list" {
		t.Error("an anonymous visit reached the app")
	}
}

func TestUIServesTheIndex(t *testing.T) {
	s, _ := newTestServer(t)
	if body := get(s, "/", true).Body.String(); body != "the list" {
		t.Errorf("body = %q", body)
	}
}

// A route the build could not know — a project created afterwards — must reach the
// app shell, not a 404. This is the case that made a new project unopenable.
func TestUIUnknownRouteIsTheAppShell(t *testing.T) {
	s, _ := newTestServer(t)
	w := get(s, "/projects/created-later", true)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Body.String() != "the app shell" {
		t.Errorf("body = %q", w.Body.String())
	}
}

// A missing asset is missing. Sending the app shell for a script would surface as a
// parse error in a console nobody reads.
func TestUIMissingAssetIs404(t *testing.T) {
	s, _ := newTestServer(t)
	w := get(s, "/_nuxt/gone.js", true)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestUIServesAGeneratedPage(t *testing.T) {
	s, root := newTestServer(t)
	if err := os.MkdirAll(filepath.Join(root, "projects", "billing"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "projects", "billing", "index.html"), []byte("that project"), 0o644); err != nil {
		t.Fatal(err)
	}
	if body := get(s, "/projects/billing", true).Body.String(); body != "that project" {
		t.Errorf("body = %q", body)
	}
}
