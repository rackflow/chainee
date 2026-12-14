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

// splash is the only page the server renders, and it is AdminLTE's login page:
// the card, the input groups with their icons, the button. Everything after
// sign-in is the front end talking to /api, so there is exactly one template to
// keep.
//
// The stylesheet and the icons come from the built front end's own bundle: the
// entry css is the AdminLTE + Bootstrap + bootstrap-icons bundle the SPA is styled
// with, and its hash is stable per build. A build that renames it changes both
// the file and this template — the splash and the app are served from the same
// directory, so there is one place to look.
var splash = template.Must(template.New("splash").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>chainee</title>
<link rel="stylesheet" href="/_nuxt/entry.Cf_-RHtx.css">
</head>
<body class="login-page bg-body-secondary">
<main class="login-box">
  <h1 class="login-logo">
    <a href="/"><b>chain</b>ee</a>
  </h1>
  <!-- /.login-logo -->
  <div class="card">
    <div class="card-body login-card-body">
      <p class="login-box-msg">
        {{if .Ended}}Your session ended. Sign in again to carry on.
        {{else}}Sign in to start your session{{end}}
      </p>

      <form action="/login" method="get">
        <div class="d-grid gap-2">
          <button type="submit" class="btn btn-primary">
            <i class="bi bi-box-arrow-in-right me-2"></i> Sign in
          </button>
        </div>
      </form>

      <p class="mb-0 text-center">
        <span class="text-muted small">One identity for the platform, the forge and the chat.</span>
      </p>
    </div>
    <!-- /.login-card-body -->
  </div>
</main>
<!-- /.login-box -->
</body>
</html>
`))
