package core

import (
	"context"
	"errors"
	"testing"
)

type fakeReader struct {
	detail ProjectDetail
	err    error
	calls  int
}

func (f *fakeReader) Get(context.Context, Session, string) (ProjectDetail, error) {
	f.calls++
	return f.detail, f.err
}

func TestGetProjectRefusesAnImpossibleNameWithoutAsking(t *testing.T) {
	r := &fakeReader{}
	if _, err := GetProject(context.Background(), Session{}, r, "Not A Name"); !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
	if r.calls != 0 {
		t.Error("a typo must not reach the cluster")
	}
}

func TestGetProjectReturnsWhatTheStoreRead(t *testing.T) {
	r := &fakeReader{detail: ProjectDetail{
		Project: Project{Name: "billing", Phase: "Ready"},
		Members: []MemberRow{{Name: "mary", Handle: "mary@example.org", Role: "maintainer", Phase: "Ready"}},
		Agents:  []AgentRow{{Name: "billing-lead", Template: "code-worker", Harness: "standard", Phase: "Ready"}},
	}}
	got, err := GetProject(context.Background(), Session{}, r, "billing")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if got.Project.Name != "billing" || len(got.Members) != 1 || len(got.Agents) != 1 {
		t.Errorf("got %+v", got)
	}
	if got.Members[0].Handle != "mary@example.org" {
		t.Errorf("member = %+v", got.Members[0])
	}
}

func TestGetProjectPassesThroughNotFound(t *testing.T) {
	r := &fakeReader{err: ErrNotFound}
	if _, err := GetProject(context.Background(), Session{}, r, "billing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}
