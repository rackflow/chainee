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
	Editor   core.ProjectEditor
	// Specs edits one agent's own rule layers, and Audit reads the trail.
	Specs    core.SpecEditor
	Audit    core.AuditReader
	// Admin is the directory's record of who is where, read with the server's
	// identity: the administration view is built from it.
	Admin    core.AdminReader
	// Teams reads and writes the platform's tenants: the team list and its users.
	Teams    core.TeamReader
	Catalog  func(ctx context.Context) (core.Catalog, error)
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
	mux.HandleFunc("/api/projects/", a.projectPath)
	mux.HandleFunc("/api/catalog", a.catalog)
	mux.HandleFunc("/api/overview", a.overview)
	mux.HandleFunc("/api/teams", a.teams)
	mux.HandleFunc("/api/audit", a.allAudit)
	mux.HandleFunc("/api/administration", a.administration)
	mux.HandleFunc("/api/budgets", a.allBudgets)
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

// overview is the landing page's data: the person's projects, and what among them is
// not working. One call, because a dashboard that needs one request per project is a
// dashboard that is slow exactly when something is broken.
func (a *API) overview(w http.ResponseWriter, r *http.Request) {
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
	o, err := core.ReadOverview(r.Context(), s, a.Detail, d.Projects)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// allBudgets is the money picture across every project the person can read: one
// line per budget, with the project it bounds. The per-project read stays for the
// project page; this is the platform's own question — what does it cost.
func (a *API) allBudgets(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.Sessions.Current(r); !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	s, ok := a.Sessions.Current(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	d, err := a.Discover(r.Context(), s)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	all, err := core.ReadAllBudgets(r.Context(), s, a.Detail, d.Projects)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, all)
}

// administration is the platform from above: every project that exists and every
// person in it, with the role they hold. Read with the server's identity because
// the question is the platform's, not one person's membership — the same question
// the directory answers for the menu.
func (a *API) administration(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.Sessions.Current(r); !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	if a.Admin == nil {
		writeJSON(w, http.StatusOK, core.Administration{Members: []core.AdminMember{}})
		return
	}
	members, err := a.Admin.AdminMembers(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, core.BuildAdministration(members))
}

// allAudit is the trail across every project the person can read: every recorded
// action, newest first, each event marked with its project. The per-project read
// stays for a project page; this is the platform's own question — "what did we do".
func (a *API) allAudit(w http.ResponseWriter, r *http.Request) {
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
	if a.Audit == nil {
		writeJSON(w, http.StatusOK, core.AllAudit{Events: []core.AuditEntry{}})
		return
	}
	d, err := a.Discover(r.Context(), s)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	all, err := core.ReadAllAudit(r.Context(), s, a.Audit, d.Projects)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, all)
}

// teams is the platform's tenant list: what teams exist, and who owns each. The
// write creates one; a team is not a namespace, so it has no lifecycle beyond the
// object.
func (a *API) teams(w http.ResponseWriter, r *http.Request) {
	s, ok := a.Sessions.Current(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	switch r.Method {
	case http.MethodGet:
		teams, err := a.Teams.ListTeams(r.Context(), s)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		if teams == nil {
			teams = []core.Team{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"teams": teams})
	case http.MethodPost:
		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross-origin write refused")
			return
		}
		var in core.NewTeam
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "the body must be JSON: "+err.Error())
			return
		}
		team, err := core.AddTeam(r.Context(), s, a.Teams, in)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, team)
	default:
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "use GET or POST")
	}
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

// projectPath routes one project or one of the four kinds inside it.
//
// The path is read in segments rather than matched with a pattern because the kinds
// share a shape: /api/projects/{project}/{kind}[/{name}]. A kind that is not one of
// the four is a 404, not a guess.
func (a *API) projectPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/projects/"), "/")
	parts := strings.Split(rest, "/")
	if len(parts) == 1 {
		a.project(w, r)
		return
	}
	project, kind := parts[0], parts[1]
	name := ""
	if len(parts) > 2 {
		name = parts[2]
	}
	if len(parts) > 4 {
		writeError(w, http.StatusNotFound, "no such path")
		return
	}

	s, ok := a.Sessions.Current(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}

	// every kind here writes, so the origin check applies to all of them before
	// anything is read from the body
	if r.Method != http.MethodGet && !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "cross-origin write refused")
		return
	}

	switch kind {
	case "members":
		a.members(w, r, s, project, name)
	case "repositories":
		a.repositories(w, r, s, project, name)
	case "agents":
		if name != "" && (len(parts) == 3 || len(parts) == 4) {
			if len(parts) == 4 && parts[3] == "specs" {
				// a write, so the origin check applies before anything else
				if !sameOrigin(r) {
					writeError(w, http.StatusForbidden, "cross-origin write refused")
					return
				}
				a.agentSpecs(w, r, s, project, name)
				return
			}
			if r.Method == http.MethodGet {
				a.agent(w, r, s, project, name)
				return
			}
		}
		a.agents(w, r, s, project, name)
	case "budgets":
		a.budgets(w, r, s, project, name)
	case "audit":
		a.audit(w, r, s, project)
	default:
		writeError(w, http.StatusNotFound, "no such thing to administer: "+kind)
	}
}

// audit is the project's trail: who did what, as far as the platform records it
// today. Sparse on purpose; see core.Audit.
func (a *API) audit(w http.ResponseWriter, r *http.Request, s core.Session, project string) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	if a.Audit == nil {
		writeJSON(w, http.StatusOK, core.Audit{Events: []core.AuditEvent{}})
		return
	}
	a2, err := core.ReadAudit(r.Context(), s, a.Audit, project)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a2)
}

func (a *API) members(w http.ResponseWriter, r *http.Request, s core.Session, project, name string) {
	switch {
	case r.Method == http.MethodPost && name == "":
		var in core.NewMember
		if !decode(w, r, &in) {
			return
		}
		m, err := core.AddMember(r.Context(), s, a.Editor, project, in)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, m)

	case r.Method == http.MethodPatch && name != "":
		var in struct {
			Role string `json:"role"`
		}
		if !decode(w, r, &in) {
			return
		}
		if err := core.SetMemberRole(r.Context(), s, a.Editor, project, name, in.Role); err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)

	case r.Method == http.MethodDelete && name != "":
		a.remove(w, r, s, project, "members", name)

	default:
		w.Header().Set("Allow", "POST, PATCH, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "use POST to add, PATCH to change a role, DELETE to remove")
	}
}

func (a *API) repositories(w http.ResponseWriter, r *http.Request, s core.Session, project, name string) {
	switch {
	case r.Method == http.MethodPost && name == "":
		var in core.NewRepository
		if !decode(w, r, &in) {
			return
		}
		repo, err := core.AddRepository(r.Context(), s, a.Editor, project, in)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, repo)

	case r.Method == http.MethodDelete && name != "":
		a.remove(w, r, s, project, "repositories", name)

	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "use POST to add, DELETE to remove")
	}
}

func (a *API) agents(w http.ResponseWriter, r *http.Request, s core.Session, project, name string) {
	switch {
	case r.Method == http.MethodPost && name == "":
		var in core.NewAgent
		if !decode(w, r, &in) {
			return
		}
		agent, err := core.AddAgent(r.Context(), s, a.Editor, project, in)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, agent)

	case r.Method == http.MethodDelete && name != "":
		a.remove(w, r, s, project, "agents", name)

	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "use POST to add, DELETE to remove")
	}
}

// agent is one agent's page: what it is made of, including its own rule layers.
func (a *API) agent(w http.ResponseWriter, r *http.Request, s core.Session, project, name string) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	detail, err := core.ReadAgent(r.Context(), s, a.Specs, project, name)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// agentSpecs replaces the agent's own rule layers. The console sends the whole
// list, in order: the order is the precedence.
func (a *API) agentSpecs(w http.ResponseWriter, r *http.Request, s core.Session, project, name string) {
	if r.Method != http.MethodPatch {
		w.Header().Set("Allow", http.MethodPatch)
		writeError(w, http.StatusMethodNotAllowed, "use PATCH to replace the layers")
		return
	}
	var in struct {
		Specs []core.SpecRef `json:"specs"`
	}
	if !decode(w, r, &in) {
		return
	}
	detail, err := core.SetAgentSpecs(r.Context(), s, a.Specs, project, name, in.Specs)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (a *API) budgets(w http.ResponseWriter, r *http.Request, s core.Session, project, name string) {
	switch {
	case r.Method == http.MethodPost && name == "":
		var in core.NewBudget
		if !decode(w, r, &in) {
			return
		}
		b, err := core.AddBudget(r.Context(), s, a.Editor, project, in)
		if err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, b)

	case r.Method == http.MethodPatch && name != "":
		var in struct {
			Amount  *int64   `json:"amount"`
			Policy  string   `json:"policy"`
			Unit    string   `json:"unit"`
			Weekly  *float64 `json:"weekly"`
			Monthly *float64 `json:"monthly"`
			Yearly  *float64 `json:"yearly"`
		}
		if !decode(w, r, &in) {
			return
		}
		if err := core.SetBudgetFull(r.Context(), s, a.Editor, project, name,
			in.Amount, in.Policy, in.Unit, in.Weekly, in.Monthly, in.Yearly); err != nil {
			writeError(w, statusFor(err), err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)

	case r.Method == http.MethodDelete && name != "":
		a.remove(w, r, s, project, "budgets", name)

	default:
		w.Header().Set("Allow", "POST, PATCH, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "use POST to declare, PATCH to change, DELETE to remove")
	}
}

func (a *API) remove(w http.ResponseWriter, r *http.Request, s core.Session, project, kind, name string) {
	if err := core.DeleteObject(r.Context(), s, a.Editor, project, kind, name); err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// decode reads a bounded JSON body, answering 400 itself when it cannot.
func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, "the body must be JSON: "+err.Error())
		return false
	}
	return true
}

// catalog is the menu a new agent is built from. Read with the console's own identity
// because the templates live outside every project, and they are not secrets.
func (a *API) catalog(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.Sessions.Current(r); !ok {
		writeError(w, http.StatusUnauthorized, "not signed in")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "use GET")
		return
	}
	if a.Catalog == nil {
		writeJSON(w, http.StatusOK, core.Catalog{})
		return
	}
	c, err := a.Catalog(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if c.Templates == nil {
		c.Templates = []core.CatalogEntry{}
	}
	if c.Harnesses == nil {
		c.Harnesses = []core.CatalogEntry{}
	}
	writeJSON(w, http.StatusOK, c)
}
