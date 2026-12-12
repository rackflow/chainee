package main

import (
	"context"
	"html/template"
	"net/http"
	"time"

	"chainee.org/chainee/web/internal/core"
)

// realClock is the only place the page asks what time it is, so discovery can be
// tested with a clock that moves.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// core turns the http session into the one the core understands.
func (s *session) core() core.Session {
	return core.Session{
		ID:          s.ID,
		Email:       s.Email,
		Username:    s.Username,
		Groups:      s.Groups,
		AccessToken: s.AccessToken,
		ExpiresAt:   s.ExpiresAt,
	}
}

// The pages are deliberately plain: one splash, one identity view. Styling comes
// later, and a template that fits in a screen is easier to replace than one that
// grew.
var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · chainee</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 16px/1.5 system-ui, sans-serif; margin: 0; display: grid; place-items: center; min-height: 100vh; }
  main { width: min(40rem, 90vw); }
  h1 { font-size: 1.4rem; margin: 0 0 .25rem; }
  p.lead { color: #666; margin: 0 0 1.5rem; }
  a.button { display: inline-block; padding: .6rem 1.2rem; border-radius: .4rem; background: #1f6feb; color: #fff; text-decoration: none; }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: .3rem 1rem; margin: 1.5rem 0; }
  dt { color: #666; }
  dd { margin: 0; font-family: ui-monospace, monospace; }
  ul { margin: 0; padding-left: 1.1rem; font-family: ui-monospace, monospace; }
  table { width: 100%; border-collapse: collapse; margin-top: .5rem; }
  th, td { text-align: left; padding: .3rem .4rem; border-bottom: 1px solid #ddd; font-weight: normal; }
  td.yes { color: #1a7f37; } td.no { color: #b35900; }
  footer { margin-top: 2rem; font-size: .85rem; color: #888; }
</style>
</head>
<body>
<main>
{{if .SignedIn}}
  <h1>{{.Title}}</h1>
  <p class="lead">Signed in. Everything below is the cluster's answer, not ours.</p>
  <dl>
    <dt>username</dt><dd>{{.Username}}</dd>
    <dt>email</dt><dd>{{.Email}}</dd>
    <dt>groups</dt><dd><ul>{{range .Groups}}<li>{{.}}</li>{{end}}</ul></dd>
  </dl>
  <h1 style="font-size:1.1rem">Your projects</h1>
  {{if .Projects}}
  <ul>{{range .Projects}}<li>{{.}}</li>{{end}}</ul>
  {{else}}
  <p>None. You are not a member of any project yet.</p>
  {{end}}
  <h1 style="font-size:1.1rem">What you may do</h1>
  <table>
    <tr><th>verb</th><th>resource</th><th>allowed</th></tr>
    {{range .Permissions}}
    <tr><td>{{.Verb}}</td><td>{{.Resource}}</td><td class="{{if .Allowed}}yes{{else}}no{{end}}">{{if .Allowed}}yes{{else}}no{{end}}</td></tr>
    {{end}}
  </table>
  <footer><a href="/logout">Sign out</a></footer>
{{else}}
  <h1>{{.Title}}</h1>
  <p class="lead">{{.Lead}}</p>
  <a class="button" href="/login">Sign in</a>
  <footer>One identity for the platform, the forge and the chat.</footer>
{{end}}
</main>
</body>
</html>
`))

type permission struct {
	Verb, Resource string
	Allowed        bool
}

// what the splash checks. Not an exhaustive list: enough to show that the answer
// comes from the cluster and differs per person.
var probes = []struct{ Group, Resource, Verb string }{
	{"factory.chainee.org", "teams", "create"},
	{"factory.chainee.org", "projects", "create"},
	{"factory.chainee.org", "members", "create"},
	{"factory.chainee.org", "repositories", "create"},
	{"", "secrets", "list"},
	{"", "namespaces", "delete"},
}

func (s *server) renderSplash(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, map[string]any{
		"Title": "chainee",
		"Lead":  "Sign in to see the platform as your own permissions allow.",
	})
}

func (s *server) renderIdentity(w http.ResponseWriter, r *http.Request, sess *session) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// discovery is the whole page: which projects this person is in, decided by the
	// cluster with their own token, and cached for the window
	disc, err := core.Discover(ctx, sess.core(), s.api, s.api, s.cache, realClock{})
	if err != nil {
		http.Error(w, "cannot ask the cluster what you may see: "+err.Error(), http.StatusBadGateway)
		return
	}

	perms := make([]permission, 0, len(probes))
	for _, p := range probes {
		name := p.Resource
		if p.Group != "" {
			name = p.Resource + "." + p.Group
		}
		perms = append(perms, permission{Verb: p.Verb, Resource: name, Allowed: s.can(ctx, sess, p.Group, p.Resource, p.Verb)})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, map[string]any{
		"Title":       "chainee",
		"SignedIn":    true,
		"Username":    sess.Username,
		"Email":       sess.Email,
		"Groups":      sess.Groups,
		"Projects":    disc.Projects,
		"Permissions": perms,
	})
}
