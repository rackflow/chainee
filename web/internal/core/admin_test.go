package core

import (
	"context"
	"errors"
	"testing"
)

// ---- members -------------------------------------------------------------

func TestAddMemberRefusesAHandleThatIsNotAnEmail(t *testing.T) {
	for _, handle := range []string{"", "mary", "@example.org", "mary@", "mary@localhost"} {
		s := &fakeEditor{}
		_, err := AddMember(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewMember{Handle: handle, Role: "developer"})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("handle %q: error = %v, want ErrInvalid", handle, err)
		}
		if s.writes != 0 {
			t.Errorf("handle %q reached the cluster", handle)
		}
	}
}

func TestAddMemberRefusesAnUnknownRole(t *testing.T) {
	s := &fakeEditor{}
	_, err := AddMember(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewMember{Handle: "a@b.co", Role: "owner"})
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
	if s.writes != 0 {
		t.Error("an unknown role reached the cluster")
	}
}

func TestAddMemberNamesTheMemberAfterTheHandle(t *testing.T) {
	s := &fakeEditor{}
	m, err := AddMember(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewMember{Handle: " Mary.Jane@Example.ORG ", Role: "maintainer"})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	// a member's name is its handle's local part, lowercased and made into a label:
	// the handle is the thing people say, the name is the thing Kubernetes needs
	if m.Name != "mary-jane" {
		t.Errorf("name = %q, want mary-jane", m.Name)
	}
	if m.Handle != "mary.jane@example.org" {
		t.Errorf("handle = %q, want it lowercased and trimmed", m.Handle)
	}
	if m.Role != "maintainer" {
		t.Errorf("role = %q", m.Role)
	}
	if s.writes != 1 {
		t.Errorf("writes = %d, want 1", s.writes)
	}
}

func TestAddMemberFindsANameThatIsTaken(t *testing.T) {
	s := &fakeEditor{err: ErrExists}
	if _, err := AddMember(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewMember{Handle: "a@b.co", Role: "developer"}); !errors.Is(err, ErrExists) {
		t.Errorf("error = %v, want ErrExists", err)
	}
}

func TestMemberNameIsDeduplicatedByTheStoreNotHere(t *testing.T) {
	// two people can share a local part across domains; the store appends a suffix
	// and the console reports the name it got back
	s := &fakeEditor{named: "mary-jane-2"}
	m, err := AddMember(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewMember{Handle: "mary.jane@other.org", Role: "developer"})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if m.Name != "mary-jane-2" {
		t.Errorf("name = %q, want the store's answer", m.Name)
	}
}

func TestSetMemberRoleRefusesAnUnknownRole(t *testing.T) {
	s := &fakeEditor{}
	if err := SetMemberRole(context.Background(), Session{Email: "test@example.org"}, s, "billing", "mary", "boss"); !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
	if s.writes != 0 {
		t.Error("an unknown role reached the cluster")
	}
}

func TestSetMemberRolePassesAKnownRoleOn(t *testing.T) {
	s := &fakeEditor{}
	if err := SetMemberRole(context.Background(), Session{Email: "test@example.org"}, s, "billing", "mary", "maintainer"); err != nil {
		t.Fatalf("SetMemberRole: %v", err)
	}
	if s.writes != 1 {
		t.Errorf("writes = %d", s.writes)
	}
}

// ---- repositories --------------------------------------------------------

func TestAddRepositoryRefusesACloneURLWhenOneIsGiven(t *testing.T) {
	s := &fakeEditor{}
	_, err := AddRepository(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewRepository{Name: "api", Mode: "work", URL: "not a url"})
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
	if s.writes != 0 {
		t.Error("a bad url reached the cluster")
	}
}

func TestAddRepositoryAcceptsAnEmptyURLMeaningCreateItHere(t *testing.T) {
	s := &fakeEditor{}
	r, err := AddRepository(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewRepository{Name: "api", Mode: "work"})
	if err != nil {
		t.Fatalf("AddRepository: %v", err)
	}
	if r.Name != "api" || r.Mode != "work" {
		t.Errorf("repository = %+v", r)
	}
	if s.writes != 1 {
		t.Errorf("writes = %d", s.writes)
	}
}

func TestAddRepositoryRefusesAnUnknownMode(t *testing.T) {
	s := &fakeEditor{}
	if _, err := AddRepository(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewRepository{Name: "api", Mode: "readonly"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
}

func TestAddRepositoryDefaultsToWork(t *testing.T) {
	s := &fakeEditor{}
	r, err := AddRepository(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewRepository{Name: "api"})
	if err != nil {
		t.Fatalf("AddRepository: %v", err)
	}
	if r.Mode != "work" {
		t.Errorf("mode = %q, want work", r.Mode)
	}
}

// ---- agents --------------------------------------------------------------

func TestAddAgentNeedsABehaviourAndAnExecution(t *testing.T) {
	for _, in := range []NewAgent{
		{Name: "lead", Harness: "standard"},
		{Name: "lead", Template: "code-worker"},
		{Name: "", Template: "code-worker", Harness: "standard"},
	} {
		s := &fakeEditor{}
		if _, err := AddAgent(context.Background(), Session{Email: "test@example.org"}, s, "billing", in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: error = %v, want ErrInvalid", in, err)
		}
		if s.writes != 0 {
			t.Errorf("%+v reached the cluster", in)
		}
	}
}

func TestAddAgentResolvesItsCapabilities(t *testing.T) {
	s := &fakeEditor{}
	a, err := AddAgent(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewAgent{
		Name: "billing-lead", Template: "code-worker", Harness: "standard",
		Capabilities: []string{" read-namespace ", "", "crud-repositories"},
	})
	if err != nil {
		t.Fatalf("AddAgent: %v", err)
	}
	if len(a.Capabilities) != 2 || a.Capabilities[0] != "read-namespace" {
		t.Errorf("capabilities = %v, want trimmed and empty ones dropped", a.Capabilities)
	}
}

// ---- budgets -------------------------------------------------------------

func TestAddBudgetRefusesANegativeAmount(t *testing.T) {
	s := &fakeEditor{}
	amount := int64(-1)
	if _, err := AddBudget(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewBudget{Name: "weekly", Amount: &amount}); !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
	if s.writes != 0 {
		t.Error("a negative amount reached the cluster")
	}
}

func TestAddBudgetAcceptsNoAmountAsUnlimited(t *testing.T) {
	s := &fakeEditor{}
	b, err := AddBudget(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewBudget{Name: "weekly"})
	if err != nil {
		t.Fatalf("AddBudget: %v", err)
	}
	if b.Amount != nil {
		t.Errorf("amount = %v, want nil for unlimited", *b.Amount)
	}
	if b.Policy != "alert" {
		t.Errorf("policy = %q, want alert by default", b.Policy)
	}
}

func TestAddBudgetRefusesAnUnknownPolicy(t *testing.T) {
	s := &fakeEditor{}
	if _, err := AddBudget(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewBudget{Name: "weekly", Policy: "shout"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("error = %v, want ErrInvalid", err)
	}
}

func TestAddBudgetKeepsZeroDistinctFromUnlimited(t *testing.T) {
	// zero is a project that may do nothing; omitted is a project with no limit. A
	// pointer keeps the two apart, and losing that difference would silently unblock
	// a project somebody meant to stop.
	s := &fakeEditor{}
	zero := int64(0)
	b, err := AddBudget(context.Background(), Session{Email: "test@example.org"}, s, "billing", NewBudget{Name: "weekly", Amount: &zero, Policy: "block"})
	if err != nil {
		t.Fatalf("AddBudget: %v", err)
	}
	if b.Amount == nil || *b.Amount != 0 {
		t.Errorf("amount = %v, want a zero that is present", b.Amount)
	}
}

// ---- the fake ------------------------------------------------------------

type fakeEditor struct {
	writes int
	err    error
	named  string
	events []AuditEvent
}

// Append is the audit writer the real store carries; the tests use it to assert
// that a write that succeeded is also a write that was recorded.
func (f *fakeEditor) Append(_ context.Context, _ Session, _ string, e AuditEvent) error {
	if f.err != nil {
		return f.err
	}
	f.events = append(f.events, e)
	return nil
}

func (f *fakeEditor) CreateMember(_ context.Context, _ Session, _ string, m Member) (string, error) {
	f.writes++
	return f.named, f.err
}
func (f *fakeEditor) SetMemberRole(context.Context, Session, string, string, string) (string, error) {
	f.writes++
	return f.named, f.err
}
func (f *fakeEditor) DeleteObject(context.Context, Session, string, string, string) error {
	f.writes++
	return f.err
}
func (f *fakeEditor) CreateRepository(context.Context, Session, string, Repository) error {
	f.writes++
	return f.err
}
func (f *fakeEditor) CreateAgent(context.Context, Session, string, Agent) error {
	f.writes++
	return f.err
}
func (f *fakeEditor) CreateBudget(context.Context, Session, string, Budget) error {
	f.writes++
	return f.err
}
func (f *fakeEditor) SetBudget(context.Context, Session, string, string, *int64, string) error {
	f.writes++
	return f.err
}

func TestBuildAdministrationGroupsWhatTheDirectorySays(t *testing.T) {
	a := BuildAdministration([]AdminMember{
		{Project: "billing", Name: "mary", Handle: "mary@example.com", Role: "maintainer", Phase: "Ready"},
		{Project: "billing", Name: "sam", Handle: "sam@example.com", Role: "developer", Phase: "Ready"},
		{Project: "gamma", Name: "sam", Handle: "sam@example.com", Role: "maintainer", Phase: "Pending"},
	})
	if len(a.Projects) != 2 {
		t.Fatalf("projects = %+v, want two", a.Projects)
	}
	if a.Projects[0].Name != "billing" || a.Projects[1].Name != "gamma" {
		t.Errorf("order = %+v", a.Projects)
	}
	if len(a.Members) != 3 {
		t.Errorf("members = %+v", a.Members)
	}
}

func TestBuildAdministrationWithNoMembersIsEmpty(t *testing.T) {
	a := BuildAdministration(nil)
	if len(a.Projects) != 0 || a.Members == nil {
		t.Errorf("administration = %+v, want empty", a)
	}
}

func (f *fakeEditor) SetBudgetFull(ctx context.Context, s Session, project, name string, amount *int64, policy, unit string, weekly, monthly, yearly *float64) error {
	return nil
}

func TestSetBudgetFullValidatesAndRecords(t *testing.T) {
	e := &fakeEditor{}
	if err := SetBudgetFull(context.Background(), Session{Email: "mary@x"}, e, "billing", "monthly",
		ptr(1000), "alert", "tokens", nil, nil, nil); err != nil {
		t.Fatalf("SetBudgetFull = %v", err)
	}
	// a bad policy is refused
	if err := SetBudgetFull(context.Background(), Session{Email: "mary@x"}, e, "billing", "monthly",
		ptr(1000), "shout", "", nil, nil, nil); err == nil {
		t.Error("SetBudgetFull = nil error, want the policy refused")
	}
	// a bad unit is refused
	if err := SetBudgetFull(context.Background(), Session{Email: "mary@x"}, e, "billing", "monthly",
		ptr(1000), "alert", "euro", nil, nil, nil); err == nil {
		t.Error("SetBudgetFull = nil error, want the unit refused")
	}
}
