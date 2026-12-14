package core

import (
	"context"
	"strings"
	"testing"
)

func ready(name string) ProjectDetail {
	return ProjectDetail{Project: Project{Name: name, Team: name, Phase: "Ready"}}
}

func TestAWorkingProjectAsksForNothing(t *testing.T) {
	o := BuildOverview([]ProjectDetail{{
		Project:      Project{Name: "billing", Phase: "Ready"},
		Members:      []MemberRow{{Name: "mary", Phase: "Ready"}},
		Repositories: []RepositoryRow{{Name: "api", Phase: "Ready"}},
		Agents:       []AgentRow{{Name: "lead", Phase: "Ready"}},
	}})
	if len(o.Attention) != 0 {
		t.Errorf("attention = %+v, want none: nothing is wrong", o.Attention)
	}
	if len(o.Projects) != 1 || o.Projects[0].Agents != 1 || o.Projects[0].Members != 1 {
		t.Errorf("projects = %+v", o.Projects)
	}
}

func TestEverythingNotReadyIsWorthSaying(t *testing.T) {
	o := BuildOverview([]ProjectDetail{{
		Project:      Project{Name: "billing", Phase: "Pending", Message: "no members yet"},
		Members:      []MemberRow{{Name: "sam", Handle: "sam@example.org", Phase: "Pending", Message: "awaiting first single-sign-on login by sam"}},
		Repositories: []RepositoryRow{{Name: "api", Phase: "Error", Message: "clone failed: bad credentials"}},
		Agents:       []AgentRow{{Name: "lead", Phase: "Pending"}},
		Budgets:      []BudgetRow{{Name: "weekly", Phase: "Error", Message: "amount cannot be negative"}},
	}})
	if len(o.Attention) != 5 {
		t.Fatalf("attention = %+v, want five things", o.Attention)
	}
	var seen []string
	for _, a := range o.Attention {
		seen = append(seen, a.Kind+":"+a.Name)
	}
	for _, want := range []string{"project:billing", "member:sam@example.org", "repository:api", "agent:lead", "budget:weekly"} {
		found := false
		for _, s := range seen {
			if s == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%s is not reported: %v", want, seen)
		}
	}
}

// An error is worse than a wait: it is the one that will not fix itself.
func TestErrorsComeFirst(t *testing.T) {
	o := BuildOverview([]ProjectDetail{{
		Project: Project{Name: "billing", Phase: "Ready"},
		Members: []MemberRow{{Name: "sam", Phase: "Pending"}},
		Agents:  []AgentRow{{Name: "lead", Phase: "Error", Message: "pod will not start"}},
	}})
	if len(o.Attention) != 2 {
		t.Fatalf("attention = %+v", o.Attention)
	}
	if o.Attention[0].Phase != "Error" {
		t.Errorf("first is %q, want the Error", o.Attention[0].Phase)
	}
}

func TestTheMessageIsCarriedNotInvented(t *testing.T) {
	o := BuildOverview([]ProjectDetail{{
		Project:      Project{Name: "billing", Phase: "Ready"},
		Repositories: []RepositoryRow{{Name: "api", Phase: "Error", Message: "clone failed: bad credentials"}},
	}})
	if len(o.Attention) != 1 {
		t.Fatalf("attention = %+v", o.Attention)
	}
	if o.Attention[0].Message != "clone failed: bad credentials" {
		t.Errorf("message = %q, want the repository's own", o.Attention[0].Message)
	}
	if o.Attention[0].Project != "billing" {
		t.Errorf("project = %q", o.Attention[0].Project)
	}
}

func TestProjectsAreSortedByName(t *testing.T) {
	o := BuildOverview([]ProjectDetail{ready("zulu"), ready("alpha"), ready("mike")})
	got := []string{o.Projects[0].Name, o.Projects[1].Name, o.Projects[2].Name}
	if got[0] != "alpha" || got[2] != "zulu" {
		t.Errorf("order = %v", got)
	}
}

func TestNobodyInNothingGetsAnEmptyOverview(t *testing.T) {
	o := BuildOverview(nil)
	if o.Projects == nil || o.Attention == nil {
		t.Errorf("nil lists would serialise as null: %+v", o)
	}
}

// ---- reading -------------------------------------------------------------

type fakeOverviewReader struct {
	details map[string]ProjectDetail
	err     error
	read    []string
}

func (f *fakeOverviewReader) Get(_ context.Context, _ Session, name string) (ProjectDetail, error) {
	f.read = append(f.read, name)
	if f.err != nil {
		return ProjectDetail{}, f.err
	}
	return f.details[name], nil
}

func TestReadOverviewReadsOnlyWhatThePersonIsIn(t *testing.T) {
	r := &fakeOverviewReader{details: map[string]ProjectDetail{"billing": ready("billing")}}
	o, err := ReadOverview(context.Background(), Session{}, r, []string{"billing"})
	if err != nil {
		t.Fatalf("ReadOverview: %v", err)
	}
	if len(o.Projects) != 1 {
		t.Errorf("projects = %+v", o.Projects)
	}
	if len(r.read) != 1 || r.read[0] != "billing" {
		t.Errorf("read %v: it must read only the namespaces the person is in", r.read)
	}
}

// One project that cannot be read must not blank the whole page: the person's other
// projects are still theirs to see.
func TestReadOverviewSurvivesOneUnreadableProject(t *testing.T) {
	r := &fakeOverviewReader{err: ErrForbidden}
	o, err := ReadOverview(context.Background(), Session{}, r, []string{"billing"})
	if err != nil {
		t.Fatalf("ReadOverview: %v", err)
	}
	if len(o.Projects) != 1 || o.Projects[0].Name != "billing" {
		t.Errorf("projects = %+v", o.Projects)
	}
	if len(o.Attention) != 1 || !strings.Contains(o.Attention[0].Message, "forbidden") {
		t.Errorf("attention = %+v, want the refusal reported as a thing to look at", o.Attention)
	}
	for _, p := range o.Projects {
		if p.Name != "billing" {
			t.Errorf("project %q in the list: the same project must not be counted twice", p.Name)
		}
	}
}

func TestSummaryCarriesTheDeclaredBudget(t *testing.T) {
	o := BuildOverview([]ProjectDetail{{
		Project: Project{Name: "billing", Phase: "Ready"},
		Budgets: []BudgetRow{
			{Name: "unlimited"},
			{Name: "core", Amount: ptr(5000)},
		},
	}})
	if o.Projects[0].Budget == nil || *o.Projects[0].Budget != 5000 {
		t.Errorf("budget = %+v, want the declared 5000", o.Projects[0].Budget)
	}

	o = BuildOverview([]ProjectDetail{{Project: Project{Name: "quiet", Phase: "Ready"}}})
	if o.Projects[0].Budget != nil {
		t.Errorf("budget = %+v, want absent: nothing declared", o.Projects[0].Budget)
	}
}

func ptr(v int64) *int64 { return &v }

func TestChatsComeFromRoomsAndChatAgents(t *testing.T) {
	o := BuildOverview([]ProjectDetail{{
		Project: Project{Name: "billing", Phase: "Ready"},
		Rooms: []RoomRow{{
			Name: "billing-general", Alias: "#billing-general:x", RoomID: "!abc:x", Phase: "Ready",
			// the room invited the discuss agent's bot account, and nobody else
			Members: []string{"@discuss-bot:demo.chainee.org", "@mary:demo.chainee.org"},
		}},
		Agents: []AgentRow{
			{Name: "discuss", Harness: "chat", Phase: "Ready"},
			{Name: "lead", Harness: "standard", Phase: "Ready"},
			{Name: "slow", Harness: "chat", Phase: "Pending"},
		},
	}})
	if len(o.Chats) != 1 {
		t.Fatalf("chats = %+v, want the one room", o.Chats)
	}
	chat := o.Chats[0]
	if chat.Room != "billing-general" || chat.Alias != "#billing-general:x" || chat.RoomID != "!abc:x" {
		t.Errorf("chat = %+v, want the room's identity", chat)
	}
	// the room invited discuss's bot, so discuss is the agent to talk to: only a
	// working chat agent, and only one the room invited
	if len(chat.Agents) != 1 || chat.Agents[0] != "discuss" {
		t.Errorf("agents = %+v, want only the invited Ready chat agent", chat.Agents)
	}
}

func TestShellAgentStaysOutOfTheProjectChat(t *testing.T) {
	o := BuildOverview([]ProjectDetail{{
		Project: Project{Name: "billing", Phase: "Ready"},
		Rooms:   []RoomRow{{Name: "billing-general", Phase: "Ready", Members: []string{"@lead-bot:demo.chainee.org"}}},
		Agents:  []AgentRow{{Name: "lead", Harness: "standard", Phase: "Ready"}},
	}})
	if len(o.Chats) != 1 || len(o.Chats[0].Agents) != 0 {
		t.Errorf("chats = %+v, want a room with nobody to address", o.Chats)
	}
}
