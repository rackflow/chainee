// Package v1 defines the factory.chainee.org API group.
package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Principal identifies an actor: type is "human" or "agent".
type Principal struct {
	Type   string `json:"type"`
	Handle string `json:"handle"`
}

// Phase is the common status phase.
type Phase string

const (
	PhasePending Phase = "Pending"
	PhaseReady   Phase = "Ready"
	PhaseError   Phase = "Error"
	// PhaseOver is a budget past its allowance: consumption reached the amount.
	PhaseOver Phase = "Over"
)

// ProviderSpec declares how to reach a capability. The product behind it is
// irrelevant to the platform.
type ProviderSpec struct {
	Capability     string `json:"capability"`               // identity|forge|gateway|messaging|compute|runtime|docs
	Endpoint       string `json:"endpoint"`                 // base URL, or image reference for runtime
	CredentialsRef string `json:"credentialsRef,omitempty"` // secret name in the platform namespace
}

type ProviderStatus struct {
	Phase   Phase  `json:"phase,omitempty"`
	Message string `json:"message,omitempty"`
}

// TeamSpec is a tenant: a product, a squad, a department.
type TeamSpec struct {
	Owner Principal `json:"owner"`
}

type TeamStatus struct {
	Phase Phase `json:"phase,omitempty"`
}

// ProjectSpec is short by design: scope, owner. An empty project is valid.
type ProjectSpec struct {
	Team  string    `json:"team"`
	Owner Principal `json:"owner"`
}

type ProjectStatus struct {
	Phase   Phase  `json:"phase,omitempty"`
	Message string `json:"message,omitempty"`
}

// BudgetSpec is what a project may spend.
//
// Tokens, per week. There is no currency: the only thing the platform can count is
// what passes through the gateway, and money is a price list that changes without
// the platform noticing.
type BudgetSpec struct {
	// Amount is tokens per week. Omitted means unlimited, which is not the same as
	// zero: zero is a project that may do nothing.
	// +optional
	Amount *int64 `json:"amount,omitempty"`
	// Policy is what happens when the amount is spent. `alert` (the default) only
	// reports; `block` stops the gateway from serving the project's model traffic.
	// +kubebuilder:validation:Enum=alert;block
	// +kubebuilder:default=alert
	// +optional
	Policy string `json:"policy,omitempty"`
	// Unit is the currency the amount is counted in: "tokens" or "dollars".
	// Absent means tokens, the platform's own unit.
	// +optional
	Unit string `json:"unit,omitempty"`
	// Weekly is dollars per week, where a project put a price on its own spend.
	// Omitted means the project declared no money limit.
	// +optional
	Weekly *float64 `json:"weekly,omitempty"`
	// Monthly is dollars per month, where a project put a price on its own spend.
	// Omitted means the project declared no money limit.
	// +optional
	Monthly *float64 `json:"monthly,omitempty"`
	// Yearly is dollars per year, where a project put a price on its own spend.
	// Omitted means the project declared no money limit.
	// +optional
	Yearly *float64 `json:"yearly,omitempty"`
	// Owner is the project whose spending this bounds. Derived by the operator from
	// the namespace, never set by hand: two places to say who owns a budget is one
	// place too many.
	// +optional
	Owner string `json:"owner,omitempty"`
}

type BudgetStatus struct {
	Phase Phase `json:"phase,omitempty"`
	// Consumption is the tokens spent in the current period, counted from the
	// gateway's token metrics.
	Consumption int64 `json:"consumption,omitempty"`
	// Observed is the gateway's cumulative token counter for this project as of
	// the last scrape: the gateway restarts its counter, so a rise is what
	// counts, and a fall means the counter started again.
	// +optional
	Observed int64 `json:"observed,omitempty"`
	// PeriodStart is the first instant of the current week, RFC 3339.
	PeriodStart string `json:"periodStart,omitempty"`
	Message     string `json:"message,omitempty"`
}

// MemberSpec binds a principal to a project with a role.
type MemberSpec struct {
	Principal Principal `json:"principal"`
	Role      string    `json:"role"`
	// Accounts is where this person can be reached; principal.handle only
	// authenticates. See docs/adr/0001-identities-and-accounts.md.
	Accounts []Account `json:"accounts,omitempty"`
	// SSHKeys are this person's public keys. They open a shell in the session
	// pods of the projects the person belongs to.
	SSHKeys []string `json:"sshKeys,omitempty"`
}

type MemberStatus struct {
	Phase      Phase             `json:"phase,omitempty"`
	SubjectIDs map[string]string `json:"subjectIDs,omitempty"`
	Message    string            `json:"message,omitempty"`
}

// RepositorySpec binds a forge repository to a project.
type RepositorySpec struct {
	URL  string `json:"url,omitempty"`  // clone URL; empty means "create empty"
	Mode string `json:"mode,omitempty"` // work|reference
	// CredentialsRef names a Secret in the project namespace holding what the
	// source needs. Either `token` alone — one opaque string, the common case for
	// a forge — or `username` with `password`, or `username` with `token`.
	CredentialsRef string `json:"credentialsRef,omitempty"`
}

type RepositoryStatus struct {
	Phase         Phase  `json:"phase,omitempty"`
	FullName      string `json:"fullName,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
	// Upstream is the URL the code came from, when it did not start here. The
	// workspace keeps it as a second remote so work can still be fetched from
	// where it actually lives; empty when the repository was created by us.
	Upstream string `json:"upstream,omitempty"`
	// Message is why the repository is not Ready: a clone that failed, a secret
	// missing its keys. Without it an Error has no explanation anywhere but the
	// operator's log.
	Message string `json:"message,omitempty"`
}

// SpecSource is one layer of rules.
type SpecSource struct {
	Layer string `json:"layer"`
	URL   string `json:"url"`
	Ref   string `json:"ref,omitempty"`
	// Path selects a subdirectory of the repository, so one specs repository can
	// carry several behaviours: everybody gets the company layer from the root,
	// and a tutor gets its own from tutor/.
	Path string `json:"path,omitempty"`
}

// TemplateSpec is what an agent is made of: behaviour, not execution.
//
// The prompt, the skills and the conventions are specs (files in git), so the
// template carries references to them, never their content.
type TemplateSpec struct {
	Model  string       `json:"model,omitempty"`  // model id passed to the runtime
	Prompt string       `json:"prompt,omitempty"` // spec path holding the prompt
	Specs  []SpecSource `json:"specs"`            // layered rules, in precedence order
}

// AgentCapabilitySpec is one skill and the permission it needs, together.
//
// They answer one question — what may this agent do, and does it know how — so
// they cannot drift: instructions for something forbidden, or a permission with
// no instructions, is not expressible.
type AgentCapabilitySpec struct {
	// Skill is where the instructions live. Content, never a runtime path: the
	// platform mounts it and the harness makes it discoverable.
	Skill SkillSource `json:"skill"`
	// Grants are Kubernetes policy rules, verbatim. No invented vocabulary: the
	// words Kubernetes already has are the ones the operator can enforce.
	Grants []GrantRule `json:"grants,omitempty"`
}

// SkillSource is a git location holding a skill, addressed by a path that must
// contain SKILL.md. Not a SpecSource: a skill is not a layer of rules, and
// borrowing that type would force a meaningless `layer` on every capability.
type SkillSource struct {
	URL  string `json:"url"`
	Ref  string `json:"ref,omitempty"`
	Path string `json:"path"`
}

// GrantRule is a PolicyRule with the fields named as Kubernetes names them.
type GrantRule struct {
	APIGroups []string `json:"apiGroups"`
	Resources []string `json:"resources"`
	Verbs     []string `json:"verbs"`
}

type AgentCapabilityStatus struct {
	Phase Phase `json:"phase,omitempty"`
	// Hash is the resolved skill content, so a changed skill is a changed agent.
	Hash    string `json:"hash,omitempty"`
	Message string `json:"message,omitempty"`
}

// HarnessSpec is how an agent runs: runtime, resources, lifecycle.
//
// Splitting this from Template means two agents can share one behaviour while
// running it with different images, sizes or lifetimes.
type HarnessSpec struct {
	Runtime string `json:"runtime"` // Provider of capability runtime
	// Session is what the agent is for: shell (a workspace a human can enter) or
	// chat (a conversation in a room, with no shell and no repository).
	Session string `json:"session,omitempty"` // shell|chat, default shell
	// AddressOnly is ignored. Every agent waits to be mentioned before it
	// speaks; speaking unprompted is not a behaviour the platform offers.
	AddressOnly bool           `json:"addressOnly,omitempty"` // deprecated, no effect
	Resources   *HarnessLimits `json:"resources,omitempty"`
}

// HarnessLimits bounds one session.
type HarnessLimits struct {
	CPURequest    string `json:"cpuRequest,omitempty"`
	MemoryRequest string `json:"memoryRequest,omitempty"`
	MemoryLimit   string `json:"memoryLimit,omitempty"`
	Storage       string `json:"storage,omitempty"`
}

type TemplateStatus struct {
	Phase Phase `json:"phase,omitempty"`
}

// RoomSpec materialises one chat room for a scope.
type RoomSpec struct {
	Scope      string `json:"scope,omitempty"`      // project | subproject | agent
	Subproject string `json:"subproject,omitempty"` // set when scope is subproject
	Agent      string `json:"agent,omitempty"`      // set when scope is agent
	Alias      string `json:"alias,omitempty"`      // local alias; derived from the scope when empty
}

// RoomStatus records what was created and who was invited.
type RoomStatus struct {
	Phase   Phase    `json:"phase,omitempty"`
	RoomID  string   `json:"roomId,omitempty"`
	Alias   string   `json:"alias,omitempty"`
	Invited []string `json:"invited,omitempty"`
	Message string   `json:"message,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

type Room struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              RoomSpec   `json:"spec"`
	Status            RoomStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

type RoomList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Room `json:"items"`
}

// Account is where a principal can be reached, on one service.
type Account struct {
	Service  string `json:"service"`            // matrix | email | slack | teams
	ID       string `json:"id"`                 // the address as that service writes it
	Provider string `json:"provider,omitempty"` // required when the id is not self-locating
}

// AgentSpec is identity: behaviour from a template, execution from a harness,
// and capabilities for the powers the instance has beyond the baseline.
type AgentSpec struct {
	Template string `json:"template"`
	Harness  string `json:"harness"`
	Replicas int32  `json:"replicas,omitempty"`
	// Capabilities names AgentCapability objects in this namespace. Grants
	// attach to the instance, never the template: one behaviour can run with two
	// different sets of powers.
	Capabilities []string `json:"capabilities,omitempty"`
	// Specs are the agent's own rule layers, appended after the template's: a
	// later layer wins, so an agent specialises its template. Empty means the
	// template's behaviour alone. Written by a maintainer, or by an agent that
	// holds a capability granting it — and every such change lands in the
	// project's audit trail.
	Specs []SpecSource `json:"specs,omitempty"`
}

type AgentStatus struct {
	Phase     Phase  `json:"phase,omitempty"`
	SpecHash  string `json:"specHash,omitempty"`
	Revision  string `json:"revision,omitempty"` // hash of template + harness + specs
	Workspace string `json:"workspace,omitempty"`
	SSHPort   int32  `json:"sshPort,omitempty"` // NodePort of the session shell
	Message   string `json:"message,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

type Harness struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              HarnessSpec   `json:"spec"`
	Status            HarnessStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

type HarnessList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Harness `json:"items"`
}

type HarnessStatus struct {
	Phase Phase `json:"phase,omitempty"`
}
