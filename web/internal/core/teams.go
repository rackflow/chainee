package core

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// A team is a tenant, and it is named like everything else here: a DNS label. The
// same shape a project has, because a team is the group a project belongs to.
var teamLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// Team is what a team is: a name, and the person who owns it. Nothing runs under
// one yet — budgets, templates and members are per project — so this is the shape
// the platform was told about, and the console shows the shape.
type Team struct {
	Name  string `json:"name"`
	Owner string `json:"owner"`
}

// NewTeam is what a person asks for.
type NewTeam struct {
	Name  string `json:"name"`
	Owner string `json:"owner"`
}

// UserRow is one person of a team, from the project that named them. A team's users
// are the people in its projects: the directory owns the identity, the Member
// records the place.
type UserRow struct {
	Handle  string `json:"handle"`
	Role    string `json:"role"`
	Phase   string `json:"phase"`
	Project string `json:"project"`
}

// TeamReader is the cluster as the team code needs it: list the teams, create one.
type TeamReader interface {
	ListTeams(ctx context.Context, s Session) ([]Team, error)
	CreateTeam(ctx context.Context, s Session, t NewTeam) error
}

// AddTeam validates, then creates. The owner is the person who created it unless
// they name another, the same rule a project follows.
func AddTeam(ctx context.Context, s Session, store TeamReader, in NewTeam) (Team, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Owner = strings.TrimSpace(in.Owner)
	if !teamLabel.MatchString(in.Name) || len(in.Name) > 63 {
		return Team{}, fmt.Errorf("%w: team name %q must be a lowercase DNS label (a-z, 0-9, -), at most 63 characters", ErrInvalid, in.Name)
	}
	if at := strings.Index(in.Owner, "@"); at < 1 || at == len(in.Owner)-1 || !strings.Contains(in.Owner[at+1:], ".") {
		return Team{}, fmt.Errorf("%w: owner %q must be an email address, since that is what identifies a person here", ErrInvalid, in.Owner)
	}
	if err := store.CreateTeam(ctx, s, in); err != nil {
		return Team{}, err
	}
	return Team{Name: in.Name, Owner: in.Owner}, nil
}

// TeamUsers reads the people of a team's projects: every Member in every project
// the team holds. The reads are per project because a project is the unit the
// cluster stores membership in; the filter that keeps a person's view to what they
// may read is the same one the projects list went through.
func TeamUsers(ctx context.Context, s Session, reader ProjectReader, projects []ProjectSummary, team string) ([]UserRow, error) {
	rows := []UserRow{}
	for _, p := range projects {
		if p.Team != team {
			continue
		}
		d, err := reader.Get(ctx, s, p.Name)
		if err != nil {
			// a project the person cannot read still has people; the row says so
			rows = append(rows, UserRow{Handle: "unreadable", Role: "-", Phase: "Error", Project: p.Name})
			continue
		}
		for _, m := range d.Members {
			rows = append(rows, UserRow{Handle: m.Handle, Role: m.Role, Phase: m.Phase, Project: p.Name})
		}
	}
	return rows, nil
}
