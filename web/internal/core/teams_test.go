package core

import (
	"context"
	"strings"
	"testing"
)

type fakeTeamStore struct {
	created []NewTeam
	fail    bool
}

func (f *fakeTeamStore) ListTeams(ctx context.Context, s Session) ([]Team, error) { return nil, nil }
func (f *fakeTeamStore) CreateTeam(ctx context.Context, s Session, t NewTeam) error {
	if f.fail {
		return ErrExists
	}
	f.created = append(f.created, t)
	return nil
}

func TestTeamNameIsValidated(t *testing.T) {
	for _, name := range []string{"", "Bad", "a b", strings.Repeat("a", 64)} {
		if _, err := AddTeam(context.Background(), Session{}, &fakeTeamStore{}, NewTeam{Name: name, Owner: "mary@example.com"}); err == nil {
			t.Errorf("AddTeam(%q) = nil error, want invalid", name)
		}
	}
}

func TestTeamOwnerIsValidated(t *testing.T) {
	for _, owner := range []string{"", "mary", "mary@", "@example.com"} {
		if _, err := AddTeam(context.Background(), Session{}, &fakeTeamStore{}, NewTeam{Name: "core", Owner: owner}); err == nil {
			t.Errorf("AddTeam(owner=%q) = nil error, want invalid", owner)
		}
	}
}

func TestAddTeamCreatesWhatWasAsked(t *testing.T) {
	f := &fakeTeamStore{}
	team, err := AddTeam(context.Background(), Session{}, f, NewTeam{Name: "core", Owner: "mary@example.com"})
	if err != nil {
		t.Fatalf("AddTeam = %v", err)
	}
	if team.Name != "core" || team.Owner != "mary@example.com" {
		t.Errorf("team = %+v", team)
	}
	if len(f.created) != 1 || f.created[0].Name != "core" {
		t.Errorf("created = %+v", f.created)
	}
}

func TestAddTeamReportsExists(t *testing.T) {
	if _, err := AddTeam(context.Background(), Session{}, &fakeTeamStore{fail: true}, NewTeam{Name: "core", Owner: "mary@example.com"}); err == nil {
		t.Error("AddTeam = nil error, want the store's refusal")
	}
}

type fakeTeamReader struct {
	teams   []Team
	failGet bool
}

func (f *fakeTeamReader) Get(ctx context.Context, s Session, name string) (ProjectDetail, error) {
	if f.failGet {
		return ProjectDetail{}, ErrExists
	}
	return ProjectDetail{
		Project: Project{Name: name, Team: "core"},
		Members: []MemberRow{
			{Handle: "mary@example.com", Role: "maintainer", Phase: "Ready"},
		},
	}, nil
}

func TestTeamUsersReadsThePeopleOfItsProjects(t *testing.T) {
	rows, err := TeamUsers(context.Background(), Session{}, &fakeTeamReader{}, []ProjectSummary{
		{Name: "billing", Team: "core"},
		{Name: "other", Team: "elsewhere"},
	}, "core")
	if err != nil {
		t.Fatalf("TeamUsers = %v", err)
	}
	if len(rows) != 1 || rows[0].Handle != "mary@example.com" || rows[0].Project != "billing" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestTeamUsersMarksWhatItCannotRead(t *testing.T) {
	rows, err := TeamUsers(context.Background(), Session{}, &fakeTeamReader{failGet: true}, []ProjectSummary{
		{Name: "billing", Team: "core"},
	}, "core")
	if err != nil {
		t.Fatalf("TeamUsers = %v", err)
	}
	if len(rows) != 1 || rows[0].Phase != "Error" {
		t.Errorf("rows = %+v, want the unreadable project marked, not dropped", rows)
	}
}
