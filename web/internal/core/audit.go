package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Audit is the trail of who did what to a project, as far as the platform can
// say it today.
//
// It is deliberately sparse. The full trail is API-server audit logging (ADR
// 0002 makes it a prerequisite); until that lands, the console records its own
// writes here, and the read path is the contract that survives: agent-driven
// changes — an agent holding a capability that grants it — enter the same list
// from the audit side later, without this shape changing.
type Audit struct {
	Events []AuditEvent `json:"events"`
}

// AuditEvent is one change: who, what, when, and the object it touched.
type AuditEvent struct {
	At      time.Time `json:"at"`
	Who     string    `json:"who"`
	Action  string    `json:"action"`
	Kind    string    `json:"kind"`
	Name    string    `json:"name"`
	Details string    `json:"details,omitempty"`
}

// AuditWriter appends one event. Append-only: no update, no delete. If the
// record cannot be written, the write it describes fails too — an action that
// cannot be attributed does not happen.
type AuditWriter interface {
	Append(ctx context.Context, s Session, project string, event AuditEvent) error
}

// AuditReader returns the events of one project, newest first.
type AuditReader interface {
	Events(ctx context.Context, s Session, project string) (Audit, error)
}

// Record builds and appends one event. It fills in who and when from the
// session and the clock, so a caller cannot forget them or forge the identity.
func Record(ctx context.Context, s Session, store AuditWriter, project, action, kind, name, details string) error {
	event := AuditEvent{
		At:      time.Now().UTC(),
		Who:     s.Email,
		Action:  action,
		Kind:    kind,
		Name:    name,
		Details: details,
	}
	if event.Who == "" {
		event.Who = s.Username
	}
	if event.Who == "" {
		return fmt.Errorf("%w: audit event has no identity, refusing to record it", ErrInvalid)
	}
	return store.Append(ctx, s, project, event)
}

// ReadAudit returns the project's events, newest first. A project with no
// record yet is an empty trail, not an error: absence of history is itself
// worth seeing.
func ReadAudit(ctx context.Context, s Session, store AuditReader, project string) (Audit, error) {
	project = strings.TrimSpace(project)
	if !dnsLabel.MatchString(project) || len(project) > 63 {
		return Audit{}, fmt.Errorf("%w: %q is not a project name", ErrInvalid, project)
	}
	a, err := store.Events(ctx, s, project)
	if err != nil {
		return Audit{}, err
	}
	sort.Slice(a.Events, func(i, j int) bool { return a.Events[i].At.After(a.Events[j].At) })
	return a, nil
}

// Marshal is how an event is stored: one JSON line, so the record stays
// append-only in any storage that can hold a list of lines.
func (e AuditEvent) Marshal() string {
	b, _ := json.Marshal(e)
	return string(b)
}
