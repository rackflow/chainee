package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"chainee.org/chainee/web/internal/core"
)

// Session is what the HTTP layer needs from a signed-in person. The interface exists
// so the handlers can be tested without OIDC.
type Session interface {
	Current(r *http.Request) (core.Session, bool)
}

// API serves the JSON contract the console's UI talks to.
//
// It holds no policy: every read and write is made as the person, through the store
// and discovery, so the cluster's RBAC stays the only authorisation.
type API struct {
	Sessions Session
	Projects core.ProjectStore
	Detail   core.ProjectReader
	Discover func(ctx context.Context, s core.Session) (core.Discovery, error)
	// Forget drops this person's cached discovery. A write changes what they are in,
	// and the cache that answers the menu would otherwise keep saying otherwise for
	// the rest of its window — the feature hiding its own effect.
	Forget func(s core.Session)
}

// Handler returns the routes.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/me", a.me)
	mux.HandleFunc("/api/projects", a.projects)
	mux.HandleFunc("/api/projects/", a.project)
	return mux
}

type meResponse struct {
	Username string   `json:"username"`
	Email    string   `json:"email"`
	Groups   []string `json:"groups"`
	Projects []string `json:"projects"`
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	s, ok := a.Sessions.Current(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	d, err := a.Discover(r.Context(), s)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, meResponse{
		Username: s.Username, Email: s.Email, Groups: s.Groups, Projects: d.Projects,
	})
}

// projects lists what the person is in, and creates a new one.
func (a *API) projects(w http.ResponseWriter, r *http.Request) {
	s, ok := a.Sessions.Current(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	switch r.Method {
	case http.MethodGet:
		d, err := a.Discover(r.Context(), s)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		list, err := core.ListProjects(r.Context(), s, a.Projects, d.Projects)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		if list == nil {
			list = []core.Project{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"projects": list})

	case http.MethodPost:
		// a write from a browser must come from this origin: the session cookie is
		// the credential, and SameSite alone is not a CSRF defence on every client
		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross-origin write refused")
			return
		}
		var in core.NewProject
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "the body must be JSON: "+err.Error())
			return
		}
		p, err := core.AddProject(r.Context(), s, a.Projects, in)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		if a.Forget != nil {
			a.Forget(s)
		}
		writeJSON(w, http.StatusCreated, p)

	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "use GET or POST")
	}
}

// project deletes one project by name.
func (a *API) project(w http.ResponseWriter, r *http.Request) {
	s, ok := a.Sessions.Current(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/projects/")
	if name == "" {
		writeError(w, http.StatusBadRequest, "a project name is required")
		return
	}

	if r.Method == http.MethodGet {
		// what the project holds: one read of one namespace, as the person
		detail, err := core.GetProject(r.Context(), s, a.Detail, name)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, detail)
		return
	}

	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "GET, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "use GET or DELETE")
		return
	}
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "cross-origin write refused")
		return
	}
	if err := core.RemoveProject(r.Context(), s, a.Projects, name); err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	if a.Forget != nil {
		a.Forget(s)
	}
	w.WriteHeader(http.StatusNoContent)
}

// sameOrigin accepts a write when the browser says it came from this host. curl and
// scripts send no Origin and are allowed: they carry the session cookie because they
// were given it, which is their own business.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	host := r.Host
	return origin == "https://"+host || origin == "http://"+host
}

// statusFor maps the core's vocabulary onto HTTP, so the mapping lives in one place.
func statusFor(err error) int {
	switch {
	case errors.Is(err, core.ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, core.ErrExists):
		return http.StatusConflict
	case errors.Is(err, core.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, core.ErrForbidden):
		return http.StatusForbidden
	}
	return http.StatusBadGateway
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	// a person's answer is never for a shared cache: it is theirs and it expires
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
