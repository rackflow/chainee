package core

import (
	"context"
	"testing"
	"time"
)

type fakeSpecStore struct {
	agent  AgentDetail
	sent   []SpecRef
	err    error
	events []AuditEvent
}

func (f *fakeSpecStore) Append(_ context.Context, _ Session, _ string, e AuditEvent) error {
	f.events = append(f.events, e)
	return nil
}

func (f *fakeSpecStore) GetAgent(_ context.Context, _ Session, _ string, _ string) (AgentDetail, error) {
	return f.agent, f.err
}
func (f *fakeSpecStore) SetAgentSpecs(_ context.Context, _ Session, _ string, _ string, specs []SpecRef) error {
	f.sent = specs
	return f.err
}

func TestSetAgentSpecsReplacesTheOwnLayers(t *testing.T) {
	s := fakeSpecStore{agent: AgentDetail{Name: "discuss"}}
	want := []SpecRef{{Layer: "framework", URL: "ssh://git@forge/specs.git", Path: "frameworks/nano"}}
	if _, err := SetAgentSpecs(context.Background(), Session{Email: "a@b.co"}, &s, "billing", "discuss", want); err != nil {
		t.Fatal(err)
	}
	if len(s.sent) != 1 || s.sent[0].Layer != "framework" {
		t.Fatalf("the store got %+v, wanted the whole list", s.sent)
	}
	if len(s.events) != 1 || s.events[0].Action != "update" || s.events[0].Kind != "agent" {
		t.Fatalf("the trail got %+v, wanted one update on the agent", s.events)
	}
}

func TestSetAgentSpecsRefusesADuplicateLayer(t *testing.T) {
	s := fakeSpecStore{}
	two := []SpecRef{
		{Layer: "framework", URL: "ssh://git@forge/x", Path: "a"},
		{Layer: "framework", URL: "ssh://git@forge/x", Path: "b"},
	}
	if _, err := SetAgentSpecs(context.Background(), Session{Email: "a@b.co"}, &s, "billing", "discuss", two); err == nil {
		t.Fatal("a repeated layer must be refused: the order is the precedence, and a twice-named layer has none")
	}
}

func TestSetAgentSpecsRefusesALayerWithoutAName(t *testing.T) {
	s := fakeSpecStore{}
	if _, err := SetAgentSpecs(context.Background(), Session{Email: "a@b.co"}, &s, "billing", "discuss",
		[]SpecRef{{URL: "ssh://git@forge/x"}}); err == nil {
		t.Fatal("a layer without a name cannot be ordered against the others")
	}
}

func TestReadAuditIsNewestFirst(t *testing.T) {
	now := time.Now()
	s := fakeAuditStore{audit: Audit{Events: []AuditEvent{
		{At: now.Add(-2 * time.Hour), Who: "a@b.co", Action: "create", Kind: "member", Name: "one"},
		{At: now, Who: "a@b.co", Action: "create", Kind: "member", Name: "three"},
		{At: now.Add(-time.Hour), Who: "a@b.co", Action: "create", Kind: "member", Name: "two"},
	}}}
	a, err := ReadAudit(context.Background(), Session{Email: "a@b.co"}, &s, "billing")
	if err != nil {
		t.Fatal(err)
	}
	if a.Events[0].Name != "three" || a.Events[2].Name != "one" {
		t.Fatalf("got %s first, wanted the newest", a.Events[0].Name)
	}
}

type fakeAuditStore struct{ audit Audit }

func (f *fakeAuditStore) Events(context.Context, Session, string) (Audit, error) { return f.audit, nil }
