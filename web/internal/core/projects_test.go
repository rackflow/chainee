package core

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeProjects struct {
	existing []Project
	created  []NewProject
	deleted  []string
	listErr  error
	createOK error
	deleteOK error
}

func (f *fakeProjects) List(context.Context, Session, []string) ([]Project, error) {
	return f.existing, f.listErr
}

func (f *fakeProjects) Create(_ context.Context, _ Session, p NewProject) error {
	if f.createOK != nil {
		return f.createOK
	}
	f.created = append(f.created, p)
	return nil
}

func (f *fakeProjects) Delete(_ context.Context, _ Session, name string) error {
	if f.deleteOK != nil {
		return f.deleteOK
	}
	f.deleted = append(f.deleted, name)
	return nil
}

func TestValidateNameIsADNSLabel(t *testing.T) {
	good := []string{"billing", "billing-2", "a", "x1-y2"}
	for _, n := range good {
		if err := ValidateNew(NewProject{Name: n, Team: "payments", Owner: "a@b.co"}); err != nil {
			t.Errorf("%q should be valid: %v", n, err)
		}
	}
	bad := []string{"", "Billing", "billing_2", "-billing", "billing-", strings.Repeat("a", 64)}
	for _, n := range bad {
		if err := ValidateNew(NewProject{Name: n, Team: "payments", Owner: "a@b.co"}); err == nil {
			t.Errorf("%q should be rejected", n)
		}
	}
}

func TestValidateRequiresTeamAndOwner(t *testing.T) {
	cases := []NewProject{
		{Name: "billing", Owner: "a@b.co"},
		{Name: "billing", Team: "payments"},
		{Name: "billing", Team: "payments", Owner: "not-an-email"},
	}
	for _, c := range cases {
		if err := ValidateNew(c); err == nil {
			t.Errorf("%+v should be rejected", c)
		}
	}
}

func TestAddProjectValidatesBeforeTouchingTheCluster(t *testing.T) {
	store := &fakeProjects{}
	_, err := AddProject(context.Background(), Session{}, store, NewProject{Name: "Bad_Name", Team: "t", Owner: "a@b.co"})
	if err == nil {
		t.Fatal("a bad name must be refused")
	}
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
	if len(store.created) != 0 {
		t.Error("nothing may reach the cluster when validation fails")
	}
}

func TestAddProjectCreatesAndReturnsIt(t *testing.T) {
	store := &fakeProjects{}
	got, err := AddProject(context.Background(), Session{}, store, NewProject{Name: "billing", Team: "payments", Owner: "mary@example.org"})
	if err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if len(store.created) != 1 || store.created[0].Name != "billing" {
		t.Fatalf("created = %+v", store.created)
	}
	if got.Name != "billing" || got.Team != "payments" || got.Owner != "mary@example.org" {
		t.Errorf("returned %+v", got)
	}
	if got.Phase == "" {
		t.Error("a returned project should carry a phase, even if it is Pending")
	}
}

func TestAddProjectPassesThroughAConflict(t *testing.T) {
	store := &fakeProjects{createOK: ErrExists}
	_, err := AddProject(context.Background(), Session{}, store, NewProject{Name: "billing", Team: "payments", Owner: "a@b.co"})
	if !errors.Is(err, ErrExists) {
		t.Errorf("error = %v, want ErrExists", err)
	}
}

func TestRemoveProjectRefusesAnImpossibleName(t *testing.T) {
	store := &fakeProjects{}
	if err := RemoveProject(context.Background(), Session{}, store, "Not A Name"); err == nil {
		t.Fatal("a name that cannot exist must be refused")
	}
	if len(store.deleted) != 0 {
		t.Error("nothing may reach the cluster")
	}
}

func TestRemoveProjectDeletes(t *testing.T) {
	store := &fakeProjects{}
	if err := RemoveProject(context.Background(), Session{}, store, "billing"); err != nil {
		t.Fatalf("RemoveProject: %v", err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "billing" {
		t.Errorf("deleted = %v", store.deleted)
	}
}

func TestListProjectsIsSortedByName(t *testing.T) {
	store := &fakeProjects{existing: []Project{{Name: "gamma"}, {Name: "alpha"}, {Name: "beta"}}}
	got, err := ListProjects(context.Background(), Session{}, store, []string{"gamma", "alpha", "beta"})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	want := []string{"alpha", "beta", "gamma"}
	for i := range want {
		if got[i].Name != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestListProjectsWithNoMembershipAsksForNothing(t *testing.T) {
	store := &fakeProjects{existing: []Project{{Name: "should-not-appear"}}}
	got, err := ListProjects(context.Background(), Session{}, store, nil)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %v, want nothing: no membership means no projects", got)
	}
}

func TestReadAllBudgetsGathersEveryProjectsBudget(t *testing.T) {
	store := &fakeOverviewReader{
		details: map[string]ProjectDetail{
			"billing": {
				Project: Project{Name: "billing"},
				Budgets: []BudgetRow{
					{Name: "billing-monthly", Amount: ptr(1000), Policy: "alert", Phase: "Ready"},
				},
			},
			"gamma": {
				Project: Project{Name: "gamma"},
				Budgets: []BudgetRow{
					{Name: "gamma-monthly", Policy: "alert", Phase: "Ready"},
				},
			},
		},
	}
	all, err := ReadAllBudgets(context.Background(), Session{}, store, []string{"billing", "gamma"})
	if err != nil {
		t.Fatalf("ReadAllBudgets = %v", err)
	}
	if len(all.Budgets) != 2 {
		t.Fatalf("budgets = %+v", all.Budgets)
	}
	if all.Budgets[0].Project != "billing" || all.Budgets[0].Budget.Amount == nil || *all.Budgets[0].Budget.Amount != 1000 {
		t.Errorf("first = %+v", all.Budgets[0])
	}
	// unlimited stays absent, and is not zero
	if all.Budgets[1].Budget.Amount != nil {
		t.Errorf("unlimited = %+v, want absent", all.Budgets[1].Budget.Amount)
	}
}

func TestReadAllBudgetsMarksWhatItCannotRead(t *testing.T) {
	store := &fakeOverviewReader{err: errors.New("no access")}
	all, err := ReadAllBudgets(context.Background(), Session{}, store, []string{"gamma"})
	if err != nil {
		t.Fatalf("ReadAllBudgets = %v", err)
	}
	if len(all.Budgets) != 1 || all.Budgets[0].Budget.Phase != "Error" {
		t.Errorf("budgets = %+v, want the unreadable project marked, not dropped", all.Budgets)
	}
}
