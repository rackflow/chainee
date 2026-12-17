package core

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// This file is the console's half of administering a project: adding people, code,
// agents and a budget.
//
// It validates what can be judged without the cluster and nothing else. What a person
// may change is the cluster's answer, given to their own token — there is no policy
// here, and that is deliberate: a second place to say who may do what is a second
// place to be wrong.

// Member is one person's membership of one project.
type Member struct {
	Name   string `json:"name"`
	Handle string `json:"handle"`
	Role   string `json:"role"`
	Phase  string `json:"phase"`
}

// NewMember is a person being added. The handle is their directory address: it is
// what identifies them, and it is not invented here.
type NewMember struct {
	Handle string `json:"handle"`
	Role   string `json:"role"`
}

// Repository is one repository bound to the project.
type Repository struct {
	Name    string `json:"name"`
	Mode    string `json:"mode"`
	URL     string `json:"url,omitempty"`
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty"`
}

// NewRepository is a repository being added. An empty URL means "create it empty in
// the project's forge organisation"; a URL means "clone this".
type NewRepository struct {
	Name string `json:"name"`
	Mode string `json:"mode"`
	URL  string `json:"url,omitempty"`
}

// Agent is one agent of the project.
type Agent struct {
	Name         string   `json:"name"`
	Template     string   `json:"template"`
	Harness      string   `json:"harness"`
	Capabilities []string `json:"capabilities,omitempty"`
	Phase        string   `json:"phase"`
	Message      string   `json:"message,omitempty"`
}

// NewAgent is an agent being added: a behaviour, an execution, and the powers it is
// given. Grants attach to the instance, never the template.
type NewAgent struct {
	Name         string   `json:"name"`
	Template     string   `json:"template"`
	Harness      string   `json:"harness"`
	Capabilities []string `json:"capabilities,omitempty"`
}

// Budget is what a project may spend, in tokens per week.
type Budget struct {
	Name    string `json:"name"`
	Amount  *int64 `json:"amount"` // nil means unlimited
	Policy  string `json:"policy"`
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty"`
	// Unit is the currency the amount is counted in: "tokens" or "dollars".
	Unit string `json:"unit,omitempty"`
	// Weekly, Monthly, Yearly are dollars per period, where a project declared
	// any. Absent means unlimited in dollars, not zero.
	Weekly  *float64 `json:"weekly,omitempty"`
	Monthly *float64 `json:"monthly,omitempty"`
	Yearly  *float64 `json:"yearly,omitempty"`
}

// NewBudget is a budget being declared. The pointer keeps "unlimited" and "zero"
// apart: one is a project with no limit, the other a project that may do nothing.
type NewBudget struct {
	Name    string `json:"name"`
	Amount  *int64 `json:"amount,omitempty"`
	Policy  string `json:"policy,omitempty"`
	Unit    string `json:"unit,omitempty"`
	Weekly  *float64 `json:"weekly,omitempty"`
	Monthly *float64 `json:"monthly,omitempty"`
	Yearly  *float64 `json:"yearly,omitempty"`
}

// Roles are the two the platform understands. A role is a permission: it decides
// whether this person may change the project's objects or only look at them.
const (
	RoleMaintainer = "maintainer"
	RoleDeveloper  = "developer"
)

// Modes are what a repository is for. A work repository is cloned into every
// session and is what agents write to; a reference one is read.
const (
	ModeWork      = "work"
	ModeReference = "reference"
)

// Policies say what happens when a budget is spent.
const (
	PolicyAlert = "alert"
	PolicyBlock = "block"
)

// Catalog is what a new agent may be built from: the behaviours and the executions
// the platform offers. Read-only, and not a permission of its own.
type Catalog struct {
	Templates []CatalogEntry `json:"templates"`
	Harnesses []CatalogEntry `json:"harnesses"`
}

// CatalogEntry is one choice, with a word about what it is.
type CatalogEntry struct {
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
	// Model is the model a template hands its runtime, where it declares one.
	// Empty for a harness, whose entry is about execution.
	Model string `json:"model,omitempty"`
	// Specs are the rule layers a template builds its behaviour from, in
	// precedence order. Empty for a harness, whose entry is about execution.
	Specs []SpecRef `json:"specs,omitempty"`
}

// SpecRef is one layer of rules, as the console shows it: where it comes from and
// which slice of it, without pretending to have read the content.
type SpecRef struct {
	Layer string `json:"layer"`
	URL   string `json:"url"`
	Ref   string `json:"ref,omitempty"`
	Path  string `json:"path,omitempty"`
}

// ProjectEditor is the cluster as this file needs it, every call made as the person.
//
// CreateMember answers with the name the member got: two people can share a local
// part across domains, so the store may append a suffix and the console must report
// what actually exists.
type ProjectEditor interface {
	// AuditWriter is part of the editor because every write below must be
	// attributable: the console records what it did, as the person who did it.
	AuditWriter
	CreateMember(ctx context.Context, s Session, project string, m Member) (name string, err error)
	SetMemberRole(ctx context.Context, s Session, project, name, role string) (newName string, err error)
	CreateRepository(ctx context.Context, s Session, project string, r Repository) error
	CreateAgent(ctx context.Context, s Session, project string, a Agent) error
	CreateBudget(ctx context.Context, s Session, project string, b Budget) error
	SetBudget(ctx context.Context, s Session, project, name string, amount *int64, policy string) error
	SetBudgetFull(ctx context.Context, s Session, project, name string, amount *int64, policy, unit string, weekly, monthly, yearly *float64) error
	// DeleteObject removes one object of one kind in the project's namespace.
	DeleteObject(ctx context.Context, s Session, project, kind, name string) error
}

// Kinds the console may delete. A list, not a free string: the adapter builds a URL
// out of it, and an invented kind would be a request nobody meant.
var deletable = map[string]bool{
	"members":      true,
	"repositories": true,
	"agents":       true,
	"budgets":      true,
}

// memberLabel turns a handle into an object name. The handle is what people say; the
// name is what Kubernetes needs, so it is derived the one way a DNS label allows.
func memberLabel(handle string) string {
	local := handle
	if at := strings.Index(handle, "@"); at >= 0 {
		local = handle[:at]
	}
	lower := strings.ToLower(local)
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteRune('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 50 {
		out = strings.Trim(out[:50], "-")
	}
	if out == "" {
		// a handle that carries no usable characters still has to become something
		// stable, and the handle itself is stable
		return "member"
	}
	return out
}

var emailish = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// AddMember validates, then adds. The directory owns people: a handle that does not
// exist there is reported by the operator, not invented here.
func AddMember(ctx context.Context, s Session, editor ProjectEditor, project string, in NewMember) (Member, error) {
	in.Handle = strings.ToLower(strings.TrimSpace(in.Handle))
	in.Role = strings.TrimSpace(in.Role)
	if !emailish.MatchString(in.Handle) {
		return Member{}, fmt.Errorf("%w: %q is not an address; a person is identified by their directory address", ErrInvalid, in.Handle)
	}
	if !validRole(in.Role) {
		return Member{}, fmt.Errorf("%w: role %q must be %s or %s", ErrInvalid, in.Role, RoleMaintainer, RoleDeveloper)
	}
	name, err := editor.CreateMember(ctx, s, project, Member{
		Name: memberLabel(in.Handle), Handle: in.Handle, Role: in.Role})
	if err != nil {
		return Member{}, err
	}
	if name == "" {
		name = memberLabel(in.Handle)
	}
	if err := Record(ctx, s, editor, project, "create", "member", name, in.Handle+" as "+in.Role); err != nil {
		return Member{}, err
	}
	return Member{Name: name, Handle: in.Handle, Role: in.Role, Phase: "Pending"}, nil
}

func validRole(role string) bool {
	return role == RoleMaintainer || role == RoleDeveloper
}

// SetMemberRole changes what one person may do. The operator rebinds their access
// from the role, so this is the only place it is written.
func SetMemberRole(ctx context.Context, s Session, editor ProjectEditor, project, name, role string) error {
	name, role = strings.TrimSpace(name), strings.TrimSpace(role)
	if name == "" {
		return fmt.Errorf("%w: a member name is required", ErrInvalid)
	}
	if !validRole(role) {
		return fmt.Errorf("%w: role %q must be %s or %s", ErrInvalid, role, RoleMaintainer, RoleDeveloper)
	}
	if _, err := editor.SetMemberRole(ctx, s, project, name, role); err != nil {
		return err
	}
	return Record(ctx, s, editor, project, "update", "member", name, "role: "+role)
}

// AddRepository validates, then adds.
func AddRepository(ctx context.Context, s Session, editor ProjectEditor, project string, in NewRepository) (Repository, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	in.Mode = strings.TrimSpace(in.Mode)
	if in.Mode == "" {
		in.Mode = ModeWork
	}
	if !dnsLabel.MatchString(in.Name) || len(in.Name) > 63 {
		return Repository{}, fmt.Errorf("%w: name %q must be a lowercase DNS label", ErrInvalid, in.Name)
	}
	if in.Mode != ModeWork && in.Mode != ModeReference {
		return Repository{}, fmt.Errorf("%w: mode %q must be %s or %s", ErrInvalid, in.Mode, ModeWork, ModeReference)
	}
	if in.URL != "" {
		u, err := url.Parse(in.URL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return Repository{}, fmt.Errorf("%w: %q is not a URL to clone from", ErrInvalid, in.URL)
		}
	}
	if err := editor.CreateRepository(ctx, s, project, Repository{Name: in.Name, Mode: in.Mode, URL: in.URL}); err != nil {
		return Repository{}, err
	}
	detail := in.Mode
	if in.URL != "" {
		detail += " from " + in.URL
	}
	if err := Record(ctx, s, editor, project, "create", "repository", in.Name, detail); err != nil {
		return Repository{}, err
	}
	return Repository{Name: in.Name, Mode: in.Mode, URL: in.URL, Phase: "Pending"}, nil
}

// AddAgent validates, then adds.
func AddAgent(ctx context.Context, s Session, editor ProjectEditor, project string, in NewAgent) (Agent, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Template = strings.TrimSpace(in.Template)
	in.Harness = strings.TrimSpace(in.Harness)
	if !dnsLabel.MatchString(in.Name) || len(in.Name) > 63 {
		return Agent{}, fmt.Errorf("%w: name %q must be a lowercase DNS label", ErrInvalid, in.Name)
	}
	if in.Template == "" {
		return Agent{}, fmt.Errorf("%w: an agent needs a template: that is its behaviour", ErrInvalid)
	}
	if in.Harness == "" {
		return Agent{}, fmt.Errorf("%w: an agent needs a harness: that is where it runs", ErrInvalid)
	}
	caps := make([]string, 0, len(in.Capabilities))
	for _, c := range in.Capabilities {
		if c = strings.TrimSpace(c); c != "" {
			caps = append(caps, c)
		}
	}
	if err := editor.CreateAgent(ctx, s, project, Agent{
		Name: in.Name, Template: in.Template, Harness: in.Harness, Capabilities: caps}); err != nil {
		return Agent{}, err
	}
	if err := Record(ctx, s, editor, project, "create", "agent", in.Name,
		in.Template+" on "+in.Harness); err != nil {
		return Agent{}, err
	}
	return Agent{Name: in.Name, Template: in.Template, Harness: in.Harness, Capabilities: caps, Phase: "Pending"}, nil
}

// AddBudget validates, then declares.
//
// Nothing enforces it: there is no gateway in the cluster, so consumption stays zero
// and the budget is a declaration. Saying so here keeps the console from presenting
// a limit as a fact.
func AddBudget(ctx context.Context, s Session, editor ProjectEditor, project string, in NewBudget) (Budget, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Policy = strings.TrimSpace(in.Policy)
	if in.Policy == "" {
		in.Policy = PolicyAlert
	}
	if !dnsLabel.MatchString(in.Name) || len(in.Name) > 63 {
		return Budget{}, fmt.Errorf("%w: name %q must be a lowercase DNS label", ErrInvalid, in.Name)
	}
	if in.Policy != PolicyAlert && in.Policy != PolicyBlock {
		return Budget{}, fmt.Errorf("%w: policy %q must be %s or %s", ErrInvalid, in.Policy, PolicyAlert, PolicyBlock)
	}
	if in.Amount != nil && *in.Amount < 0 {
		return Budget{}, fmt.Errorf("%w: a budget cannot spend less than nothing", ErrInvalid)
	}
	b := Budget{Name: in.Name, Amount: in.Amount, Policy: in.Policy,
		Unit: in.Unit, Weekly: in.Weekly, Monthly: in.Monthly, Yearly: in.Yearly}
	if err := editor.CreateBudget(ctx, s, project, b); err != nil {
		return Budget{}, err
	}
	amount := "no limit"
	if in.Amount != nil {
		unit := in.Unit
		if unit == "" {
			unit = "tokens"
		}
		amount = strconv.FormatInt(*in.Amount, 10) + " " + unit + " a week"
	}
	if err := Record(ctx, s, editor, project, "create", "budget", in.Name,
		amount+", "+in.Policy); err != nil {
		return Budget{}, err
	}
	return b, nil
}

// SetBudgetFull replaces the amount, the policy and the money fields of an existing
// budget. The money fields are per-period dollar declarations; absent means the
// project declared none for that period.
func SetBudgetFull(ctx context.Context, s Session, editor ProjectEditor, project, name string,
	amount *int64, policy, unit string, weekly, monthly, yearly *float64) error {
	name, policy = strings.TrimSpace(name), strings.TrimSpace(policy)
	if name == "" {
		return fmt.Errorf("%w: a budget name is required", ErrInvalid)
	}
	if policy != PolicyAlert && policy != PolicyBlock {
		return fmt.Errorf("%w: policy %q must be %s or %s", ErrInvalid, policy, PolicyAlert, PolicyBlock)
	}
	if amount != nil && *amount < 0 {
		return fmt.Errorf("%w: a budget cannot spend less than nothing", ErrInvalid)
	}
	if unit != "" && unit != "tokens" && unit != "dollars" {
		return fmt.Errorf("%w: unit %q must be tokens or dollars", ErrInvalid, unit)
	}
	if err := editor.SetBudgetFull(ctx, s, project, name, amount, policy, unit, weekly, monthly, yearly); err != nil {
		return err
	}
	shown := "no limit"
	if amount != nil {
		u := unit
		if u == "" {
			u = "tokens"
		}
		shown = strconv.FormatInt(*amount, 10) + " " + u + " a week"
	}
	if err := Record(ctx, s, editor, project, "update", "budget", name, shown+", "+policy); err != nil {
		return err
	}
	return nil
}

// SetBudget replaces the amount and the policy of an existing budget.
func SetBudget(ctx context.Context, s Session, editor ProjectEditor, project, name string, amount *int64, policy string) error {
	name, policy = strings.TrimSpace(name), strings.TrimSpace(policy)
	if name == "" {
		return fmt.Errorf("%w: a budget name is required", ErrInvalid)
	}
	if policy != PolicyAlert && policy != PolicyBlock {
		return fmt.Errorf("%w: policy %q must be %s or %s", ErrInvalid, policy, PolicyAlert, PolicyBlock)
	}
	if amount != nil && *amount < 0 {
		return fmt.Errorf("%w: a budget cannot spend less than nothing", ErrInvalid)
	}
	if err := editor.SetBudget(ctx, s, project, name, amount, policy); err != nil {
		return err
	}
	shown := "no limit"
	if amount != nil {
		shown = strconv.FormatInt(*amount, 10) + " tokens a week"
	}
	return Record(ctx, s, editor, project, "update", "budget", name, shown+", "+policy)
}

// DeleteObject removes one member, repository, agent or budget.
func DeleteObject(ctx context.Context, s Session, editor ProjectEditor, project, kind, name string) error {
	kind = strings.TrimSpace(kind)
	name = strings.TrimSpace(name)
	if !deletable[kind] {
		return fmt.Errorf("%w: %q is not something the console deletes", ErrInvalid, kind)
	}
	if !dnsLabel.MatchString(name) {
		return fmt.Errorf("%w: %q is not an object name", ErrInvalid, name)
	}
	if err := editor.DeleteObject(ctx, s, project, kind, name); err != nil {
		return err
	}
	return Record(ctx, s, editor, project, "delete", kind, name, "")
}

// Administration is what the platform looks like from above: every project that
// exists, and every person in it, with the role they hold. It is the answer to
// "who is where" for the person who administers the platform, and it is built
// from the directory's own records — the Member objects the operator writes — not
// from a second membership store.
type Administration struct {
	Projects []AdminProject `json:"projects"`
	Members  []AdminMember  `json:"members"`
}

// AdminProject is one project of the platform, with its team and phase.
type AdminProject struct {
	Name  string `json:"name"`
	Team  string `json:"team"`
	Phase string `json:"phase"`
}

// AdminMember is one person of one project: the handle, the role, and the project.
type AdminMember struct {
	Project string `json:"project"`
	Name    string `json:"name"`
	Handle  string `json:"handle"`
	Role    string `json:"role"`
	Phase   string `json:"phase"`
}

// AdminReader is the directory as the administration view needs it: the
// memberships, read with the server's identity.
type AdminReader interface {
	AdminMembers(ctx context.Context) ([]AdminMember, error)
}

// BuildAdministration assembles the view: the memberships as the directory knows
// them, grouped under the projects they live in. The directory is the source of
// truth for who is where; nothing here invents a person.
func BuildAdministration(members []AdminMember) Administration {
	out := Administration{Members: members}
	if out.Members == nil {
		out.Members = []AdminMember{}
	}
	seen := map[string]bool{}
	for _, m := range out.Members {
		if !seen[m.Project] {
			seen[m.Project] = true
			out.Projects = append(out.Projects, AdminProject{Name: m.Project, Phase: m.Phase})
		}
	}
	return out
}
