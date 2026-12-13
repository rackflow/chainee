package main

import (
	"html/template"
	"time"

	"chainee.org/chainee/web/internal/core"
)

// realClock is what the server asks for the time, so discovery's cache window can be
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

// splashData is all the splash says. One field, because the splash is one page: the
// only thing that varies is whether the visitor was signed out or timed out.
type splashData struct {
	Ended bool
}

// splash is the only page the server renders. Everything after sign-in is the front
// end talking to /api, so there is exactly one template to keep, and it fits on a
// screen.
var splash = template.Must(template.New("splash").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>chainee</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 16px/1.5 system-ui, -apple-system, sans-serif; margin: 0;
         display: grid; place-items: center; min-height: 100vh; }
  main { width: min(34rem, 90vw); text-align: center; }
  h1 { font-size: 1.6rem; margin: 0 0 .4rem; letter-spacing: -.01em; }
  p { color: #6b7280; margin: 0; }
  a.button { display: inline-block; margin-top: 1.6rem; padding: .65rem 1.5rem;
             border-radius: .45rem; background: #1f6feb; color: #fff;
             text-decoration: none; font-weight: 500; }
  a.button:hover { background: #1a5fd0; }
  footer { margin-top: 2.5rem; font-size: .85rem; color: #9ca3af; }
</style>
</head>
<body>
<main>
  <h1>chainee</h1>
  {{if .Ended}}<p>Your session ended. Sign in again to carry on.</p>
  {{else}}<p>Sign in to see the platform as your own permissions allow.</p>{{end}}
  <a class="button" href="/login">Sign in</a>
  <footer>One identity for the platform, the forge and the chat.</footer>
</main>
</body>
</html>
`))
