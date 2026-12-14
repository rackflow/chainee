package core

import (
	"context"
	"sort"
	"strings"
)

// Overview is what one person's projects add up to, and what among them is not
// working.
//
// It exists because a list of names is not a place to start work: the question a
// person has on arrival is "is anything wrong", and the answer belongs on one
// screen rather than behind a click per project.
type Overview struct {
	Projects  []ProjectSummary `json:"projects"`
	Attention []Attention      `json:"attention"`
	// Chats are the conversations this person can join: one per project room, with
	// the agent that answers when addressed. It is what "talk to the project"
	// resolves to without a second read.
	Chats []Chat `json:"chats"`
}

// Chat is one project room the person is invited to, and who is listening.
type Chat struct {
	Project string   `json:"project"`
	Room    string   `json:"room"`
	Alias   string   `json:"alias,omitempty"`
	RoomID  string   `json:"roomId,omitempty"`
	Phase   string   `json:"phase"`
	Agents  []string `json:"agents,omitempty"`
}

// ProjectSummary is one project in a line: what it holds and whether it works.
type ProjectSummary struct {
	Name         string `json:"name"`
	Team         string `json:"team"`
	Phase        string `json:"phase"`
	Members      int    `json:"members"`
	Repositories int    `json:"repositories"`
	Agents       int    `json:"agents"`
	// Budget is the amount the project declared it may spend. Absent means the
	// project has not declared a limit, which is not the same as unlimited.
	Budget *int64 `json:"budget,omitempty"`
}

// invitedAgents are the chat agents invited to a room: the room's invitations,
// matched against the agents the project holds, filtered to chat harnesses that are
// Ready. The match is by name: the agent protonphoton-discuss invites
// @protonphoton-discuss-bot, the bot account is the agent with a bot suffix, and a
// room that invited no agent invites nobody.
func invitedAgents(room RoomRow, agents []AgentRow) []string {
	// who the room invited, as local parts of matrix ids
	invited := map[string]bool{}
	for _, id := range room.Members {
		// "@protonphoton-discuss-bot:server" -> "protonphoton-discuss-bot"
		at := strings.Index(id, "@")
		colon := strings.Index(id, ":")
		if at < 0 || colon < 0 || colon < at {
			continue
		}
		invited[id[at+1:colon]] = true
	}
	var out []string
	for _, a := range agents {
		if a.Harness != "chat" || a.Phase != "Ready" {
			continue
		}
		if invited[a.Name+"-bot"] || invited[a.Name] {
			out = append(out, a.Name)
		}
	}
	return out
}

// declaredBudget is the amount a project declared it may spend: the first budget
// that carries an amount. No budget, or none with an amount, is no declared limit.
func declaredBudget(rows []BudgetRow) *int64 {
	for _, b := range rows {
		if b.Amount != nil {
			return b.Amount
		}
	}
	return nil
}

// Attention is one thing that is not Ready, and where it is.
type Attention struct {
	Project string `json:"project"`
	Kind    string `json:"kind"` // project, member, repository, agent, budget
	Name    string `json:"name"`
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty"`
}

// severity orders the list: an Error will not fix itself, a wait may.
func severity(phase string) int {
	switch phase {
	case "Error":
		return 0
	case "Pending":
		return 1
	case "":
		return 2 // nothing has reconciled it yet, which is also a wait
	}
	return 3
}

// BuildOverview turns what was read into what a person needs to know.
//
// Pure, so the rule "what is worth saying" is testable without a cluster. Only
// exceptional states are collected: a working project produces nothing here, which is
// the point.
func BuildOverview(details []ProjectDetail) Overview {
	out := Overview{Projects: []ProjectSummary{}, Attention: []Attention{}}
	for _, d := range details {
		out.Projects = append(out.Projects, ProjectSummary{
			Name: d.Project.Name, Team: d.Project.Team, Phase: d.Project.Phase,
			Members: len(d.Members), Repositories: len(d.Repositories), Agents: len(d.Agents),
			Budget: declaredBudget(d.Budgets),
		})
		if d.Project.Phase != "Ready" {
			out.Attention = append(out.Attention, Attention{
				Project: d.Project.Name, Kind: "project", Name: d.Project.Name,
				Phase: d.Project.Phase, Message: d.Project.Message})
		}
		for _, m := range d.Members {
			if m.Phase != "Ready" {
				// the handle is what identifies a person to another person; the object
				// name is where Kubernetes keeps them
				name := m.Handle
				if name == "" {
					name = m.Name
				}
				out.Attention = append(out.Attention, Attention{
					Project: d.Project.Name, Kind: "member", Name: name,
					Phase: m.Phase, Message: m.Message})
			}
		}
		for _, r := range d.Repositories {
			if r.Phase != "Ready" {
				out.Attention = append(out.Attention, Attention{
					Project: d.Project.Name, Kind: "repository", Name: r.Name,
					Phase: r.Phase, Message: r.Message})
			}
		}
		for _, a := range d.Agents {
			if a.Phase != "Ready" {
				out.Attention = append(out.Attention, Attention{
					Project: d.Project.Name, Kind: "agent", Name: a.Name,
					Phase: a.Phase, Message: a.Message})
			}
		}
		for _, b := range d.Budgets {
			if b.Phase != "Ready" {
				out.Attention = append(out.Attention, Attention{
					Project: d.Project.Name, Kind: "budget", Name: b.Name,
					Phase: b.Phase, Message: b.Message})
			}
		}
		for _, room := range d.Rooms {
			chat := Chat{Project: d.Project.Name, Room: room.Name,
				Alias: room.Alias, RoomID: room.RoomID, Phase: room.Phase}
			// who answers here: a chat agent that is invited to the room. The room
			// carries the invitations, so the pairing is the cluster's own, not a
			// guess: an agent invited to the room, ready, is the agent to talk to.
			// A shell agent keeps to its own workspace and is never proposed here.
			invited := invitedAgents(room, d.Agents)
			chat.Agents = invited
			out.Chats = append(out.Chats, chat)
		}
	}

	sort.Slice(out.Projects, func(i, j int) bool { return out.Projects[i].Name < out.Projects[j].Name })
	sort.SliceStable(out.Attention, func(i, j int) bool {
		a, b := out.Attention[i], out.Attention[j]
		if severity(a.Phase) != severity(b.Phase) {
			return severity(a.Phase) < severity(b.Phase)
		}
		if a.Project != b.Project {
			return a.Project < b.Project
		}
		return a.Kind < b.Kind
	})
	return out
}

// ReadOverview reads each of the person's projects and reduces them.
//
// One read per project, as the person. A project the cluster refuses is reported as
// something to look at rather than hidden: a page that silently drops what it could
// not read is a page that lies by omission.
func ReadOverview(ctx context.Context, s Session, reader ProjectReader, namespaces []string) (Overview, error) {
	details := make([]ProjectDetail, 0, len(namespaces))
	for _, ns := range namespaces {
		d, err := reader.Get(ctx, s, ns)
		if err != nil {
			// a refusal is a fact about access, and it is shown like any other thing
			// that is not working rather than dropped: a page that hides what it could
			// not read lies by omission
			details = append(details, ProjectDetail{Project: Project{
				Name: ns, Phase: "Error", Message: err.Error()}})
			continue
		}
		details = append(details, d)
	}
	return BuildOverview(details), nil
}
