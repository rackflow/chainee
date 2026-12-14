package core

import (
	"context"
	"testing"
	"time"
)


func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("bad time %q: %v", s, err)
	}
	return ts
}

type crossAuditStore struct {
	trails map[string]Audit
	fail   map[string]bool
}

func (f *crossAuditStore) Events(ctx context.Context, s Session, project string) (Audit, error) {
	if f.fail[project] {
		return Audit{}, ErrExists
	}
	if a, ok := f.trails[project]; ok {
		return a, nil
	}
	return Audit{Events: []AuditEvent{}}, nil
}

func TestReadAllAuditGathersEveryProjectsTrail(t *testing.T) {
	store := &crossAuditStore{
		trails: map[string]Audit{
			"billing": {Events: []AuditEvent{
				{At: mustTime(t, "2026-01-02T00:00:00Z"), Who: "mary@x", Action: "update", Kind: "agent", Name: "lead"},
			}},
			"gamma": {Events: []AuditEvent{
				{At: mustTime(t, "2026-01-01T00:00:00Z"), Who: "mary@x", Action: "create", Kind: "agent", Name: "discuss"},
			}},
		},
	}
	a, err := ReadAllAudit(context.Background(), Session{}, store, []string{"billing", "gamma"})
	if err != nil {
		t.Fatalf("ReadAllAudit = %v", err)
	}
	if len(a.Events) != 2 {
		t.Fatalf("events = %+v", a.Events)
	}
	// newest first
	if a.Events[0].Event.Kind != "agent" || a.Events[0].Event.Name != "lead" {
		t.Errorf("first = %+v, want the newest event", a.Events[0])
	}
	if a.Events[0].Project != "billing" || a.Events[1].Project != "gamma" {
		t.Errorf("projects = %q %q", a.Events[0].Project, a.Events[1].Project)
	}
}

func TestReadAllAuditMarksWhatItCannotRead(t *testing.T) {
	store := &crossAuditStore{fail: map[string]bool{"gamma": true}}
	a, err := ReadAllAudit(context.Background(), Session{}, store, []string{"gamma"})
	if err != nil {
		t.Fatalf("ReadAllAudit = %v", err)
	}
	if len(a.Events) != 1 || a.Events[0].Event.Action != "unreadable" || a.Events[0].Project != "gamma" {
		t.Errorf("events = %+v, want the unreadable project marked, not dropped", a.Events)
	}
}
