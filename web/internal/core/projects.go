package core

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Project is one project, as the console shows it.
type Project struct {
	Name    string `json:"name"`
	Team    string `json:"team"`
	Owner   string `json:"owner"`
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty"`
}

// NewProject is what a person asks for. The name is the namespace: a project is a
// namespace, so the name is the whole address.
type NewProject struct {
	Name  string `json:"name"`
	Team  string `json:"team"`
	Owner string `json:"owner"`
}

// ErrInvalid is a refusal the person can fix: a bad name, a missing field. Anything
// else is a condition they cannot fix, and the message says which.
var (
	ErrInvalid   = fmt.Errorf("invalid")
	ErrExists    = fmt.Errorf("already exists")
	ErrNotFound  = fmt.Errorf("not found")
	ErrForbidden = fmt.Errorf("forbidden")
)

// ProjectStore is the cluster, as this package needs it. Every call is made as the
// person: nothing here reads or writes with the server's own identity.
type ProjectStore interface {
	List(ctx context.Context, s Session, namespaces []string) ([]Project, error)
	Create(ctx context.Context, s Session, p NewProject) error
	// Delete removes the project object. The namespace survives: deleting it would
	// take every agent, repository clone and volume with it, and that is not what a
	// button in a list should do.
	Delete(ctx context.Context, s Session, name string) error
}

// A project name is a namespace name, so it is a DNS label and no more than 63
// characters.
var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// ValidateNew refuses what cannot work, before anything is sent to the cluster.
func ValidateNew(p NewProject) error {
	if !dnsLabel.MatchString(p.Name) || len(p.Name) > 63 {
		return fmt.Errorf("%w: name %q must be a lowercase DNS label (a-z, 0-9, -), at most 63 characters", ErrInvalid, p.Name)
	}
	if !dnsLabel.MatchString(p.Team) || len(p.Team) > 63 {
		return fmt.Errorf("%w: team %q must be a lowercase DNS label", ErrInvalid, p.Team)
	}
	if at := strings.Index(p.Owner, "@"); at < 1 || at == len(p.Owner)-1 || !strings.Contains(p.Owner[at+1:], ".") {
		return fmt.Errorf("%w: owner %q must be an email address, since that is what identifies a person here", ErrInvalid, p.Owner)
	}
	return nil
}

// AddProject validates, then creates. The returned project is what the person should
// expect to see: Pending, because a project is not usable until its namespace and
// the rest of it are reconciled.
func AddProject(ctx context.Context, s Session, store ProjectStore, in NewProject) (Project, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Team = strings.TrimSpace(in.Team)
	in.Owner = strings.TrimSpace(in.Owner)
	if err := ValidateNew(in); err != nil {
		return Project{}, err
	}
	if err := store.Create(ctx, s, in); err != nil {
		return Project{}, err
	}
	return Project{Name: in.Name, Team: in.Team, Owner: in.Owner, Phase: "Pending"}, nil
}

// RemoveProject validates the name and deletes the project object.
func RemoveProject(ctx context.Context, s Session, store ProjectStore, name string) error {
	name = strings.TrimSpace(name)
	if !dnsLabel.MatchString(name) || len(name) > 63 {
		return fmt.Errorf("%w: %q is not a project name", ErrInvalid, name)
	}
	return store.Delete(ctx, s, name)
}

// ListProjects returns the projects in the given namespaces, sorted by name.
//
// No namespaces means no projects: the caller's membership is the input, so an
// empty question can only have an empty answer.
func ListProjects(ctx context.Context, s Session, store ProjectStore, namespaces []string) ([]Project, error) {
	if len(namespaces) == 0 {
		return nil, nil
	}
	projects, err := store.List(ctx, s, namespaces)
	if err != nil {
		return nil, err
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].Name < projects[j].Name })
	return projects, nil
}

// ProjectDetail is what a project contains: the object itself and the platform
// objects declared in its namespace.
//
// It is one read of one namespace, because a project *is* a namespace: there is no
// second place to look and no join to make.
type ProjectDetail struct {
	Project      Project         `json:"project"`
	Members      []MemberRow     `json:"members"`
	Repositories []RepositoryRow `json:"repositories"`
	Agents       []AgentRow      `json:"agents"`
	Budgets      []BudgetRow     `json:"budgets"`
	Rooms        []RoomRow       `json:"rooms"`
	Capabilities []CapabilityRow `json:"capabilities"`
}

// MemberRow is one person in the project.
type MemberRow struct {
	Name    string `json:"name"`
	Handle  string `json:"handle"`
	Role    string `json:"role"`
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty"`
}

// RepositoryRow is one repository bound to the project.
type RepositoryRow struct {
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	FullName string `json:"fullName,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Phase    string `json:"phase"`
	Message  string `json:"message,omitempty"`
}

// AgentRow is one agent of the project.
type AgentRow struct {
	Name     string `json:"name"`
	Template string `json:"template"`
	Harness  string `json:"harness"`
	Phase    string `json:"phase"`
	Revision string `json:"revision,omitempty"`
	SSHPort  int32  `json:"sshPort,omitempty"`
	Message  string `json:"message,omitempty"`
}

// RoomRow is one room of the project.
type RoomRow struct {
	Name    string   `json:"name"`
	Alias   string   `json:"alias,omitempty"`
	RoomID  string   `json:"roomId,omitempty"`
	Phase   string   `json:"phase"`
	Invited int      `json:"invited"`
	// Members are the matrix ids the room invited. They name who answers: the
	// chat agent's bot account is on the list.
	Members []string `json:"members,omitempty"`
}

// BudgetRow is what a project may spend, and what is known about its spending.
type BudgetRow struct {
	Name        string `json:"name"`
	Amount      *int64 `json:"amount"`
	Policy      string `json:"policy"`
	Phase       string `json:"phase"`
	Consumption int64  `json:"consumption"`
	Message     string `json:"message,omitempty"`
	// Unit is the currency the amount is counted in: "tokens" or "dollars".
	// A budget that predates the field is a token budget, the platform's own
	// unit: what passes through the gateway is what the platform can count.
	Unit string `json:"unit,omitempty"`
	// Money fields are what a project declared in dollars, where it declared
	// any: the per-week, per-month and per-year amounts. Absent means the
	// project declared no money limit — unlimited in dollars, not zero.
	Weekly  *float64 `json:"weekly,omitempty"`
	Monthly *float64 `json:"monthly,omitempty"`
	Yearly  *float64 `json:"yearly,omitempty"`
}

// CapabilityRow is one capability an agent may use.
type CapabilityRow struct {
	Name  string `json:"name"`
	Phase string `json:"phase"`
	Hash  string `json:"hash,omitempty"`
}

// ProjectReader reads one project and what it holds. Separate from ProjectStore
// because listing and reading a whole namespace are different questions.
type ProjectReader interface {
	Get(ctx context.Context, s Session, name string) (ProjectDetail, error)
}

// GetProject validates the name, then reads. A name that cannot exist is refused
// without asking the cluster, so a typo in a URL costs nothing.
func GetProject(ctx context.Context, s Session, store ProjectReader, name string) (ProjectDetail, error) {
	name = strings.TrimSpace(name)
	if !dnsLabel.MatchString(name) || len(name) > 63 {
		return ProjectDetail{}, fmt.Errorf("%w: %q is not a project name", ErrInvalid, name)
	}
	return store.Get(ctx, s, name)
}

// AllBudgets is the platform's money picture, one line per budget of every
// project the person can read. It exists because "what does the platform cost"
// is asked across projects, not per namespace — the same shape as the audit
// trail's cross-project read.
type AllBudgets struct {
	Budgets []BudgetLine `json:"budgets"`
}

// BudgetLine is one project's budget: the project it bounds and the declared
// amounts. Unlimited stays absent; that is the platform's own distinction.
type BudgetLine struct {
	Project string `json:"project"`
	Budget  BudgetRow `json:"budget"`
}

// ReadAllBudgets reads each project's budgets in order. A project whose budgets
// cannot be read is marked, not dropped: absence is worth seeing.
func ReadAllBudgets(ctx context.Context, s Session, reader ProjectReader, projects []string) (AllBudgets, error) {
	out := AllBudgets{Budgets: []BudgetLine{}}
	for _, project := range projects {
		d, err := reader.Get(ctx, s, project)
		if err != nil {
			out.Budgets = append(out.Budgets, BudgetLine{
				Project: project,
				Budget:  BudgetRow{Name: "-", Phase: "Error", Message: err.Error()},
			})
			continue
		}
		for _, b := range d.Budgets {
			out.Budgets = append(out.Budgets, BudgetLine{Project: project, Budget: b})
		}
	}
	return out, nil
}
