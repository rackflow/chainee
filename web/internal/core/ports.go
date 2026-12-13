// Package core is what the console decides, with no knowledge of Kubernetes, HTTP
// or OIDC. Adapters implement the ports below; the tests use fakes.
package core

import (
	"context"
	"time"
)

// Session is a signed-in person. It carries the access token because every call
// that decides something is made as them, never as the server.
type Session struct {
	ID          string
	Email       string
	Username    string
	Groups      []string
	AccessToken string
	ExpiresAt   time.Time
}

// Membership is one person's membership of one project, as the platform records it:
// a namespace, and the address of the person in it. Nothing else is needed to answer
// which projects somebody is in.
type Membership struct {
	Namespace string
	Email     string
}

// Directory reads what exists, with the server's read-only identity. It answers
// "which memberships are recorded", never "what may this person see" — that is the
// Authorizer's question, asked with their token.
type Directory interface {
	Members(ctx context.Context) ([]Membership, error)
}

// Authorizer asks the cluster what a person may do. Its answers are the
// authorisation; nothing here decides on its own.
type Authorizer interface {
	CanRead(ctx context.Context, s Session, namespace string) (bool, error)
}

// Cache remembers one person's discovery for a while. Keyed by session, because two
// sessions of the same person are still two tokens and a shared entry would outlive
// one of them.
type Cache interface {
	Get(key string) (Discovery, bool)
	Set(key string, d Discovery, at time.Time)
}

// Clock exists so the cache window can be tested without sleeping.
type Clock interface {
	Now() time.Time
}
