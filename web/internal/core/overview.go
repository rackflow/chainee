package core

import (
	"context"
	"sort"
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
}

// ProjectSummary is one project in a line: what it holds and whether it works.
type ProjectSummary struct {
	Name         string `json:"name"`
	Team         string `json:"team"`
	Phase        string `json:"phase"`
	Members      int    `json:"members"`
	Repositories int    `json:"repositories"`
	Agents       int    `json:"agents"`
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
