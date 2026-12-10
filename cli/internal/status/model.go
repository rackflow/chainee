// Package status builds a report of what the platform has reconciled.
//
// It knows nothing about terminals or output formats: it gathers state and
// derives the action a human must take, and hands a plain data structure to a
// renderer.
package status

// Report is the whole platform view.
type Report struct {
	Projects []Project `json:"projects" yaml:"projects"`
}

// Project is one project and everything scoped to it.
type Project struct {
	Name         string       `json:"name" yaml:"name"`
	Namespace    string       `json:"namespace" yaml:"namespace"`
	Phase        string       `json:"phase" yaml:"phase"`
	Message      string       `json:"message,omitempty" yaml:"message,omitempty"`
	Action       string       `json:"action,omitempty" yaml:"action,omitempty"`
	Members      []Member     `json:"members,omitempty" yaml:"members,omitempty"`
	Repositories []Repository `json:"repositories,omitempty" yaml:"repositories,omitempty"`
	Agents       []Agent      `json:"agents,omitempty" yaml:"agents,omitempty"`
	Rooms        []Room       `json:"rooms,omitempty" yaml:"rooms,omitempty"`
}

// Member is a principal bound to a project.
type Member struct {
	Name    string `json:"name" yaml:"name"`
	Handle  string `json:"handle" yaml:"handle"`
	Phase   string `json:"phase" yaml:"phase"`
	Message string `json:"message,omitempty" yaml:"message,omitempty"`
	Action  string `json:"action,omitempty" yaml:"action,omitempty"`
}

// Repository is a forge repository bound to a project.
type Repository struct {
	Name     string `json:"name" yaml:"name"`
	FullName string `json:"fullName,omitempty" yaml:"fullName,omitempty"`
	Mode     string `json:"mode,omitempty" yaml:"mode,omitempty"`
	Phase    string `json:"phase" yaml:"phase"`
	Message  string `json:"message,omitempty" yaml:"message,omitempty"`
}

// Agent is a running or declared agent of a project.
type Agent struct {
	Name     string `json:"name" yaml:"name"`
	Template string `json:"template,omitempty" yaml:"template,omitempty"`
	Replicas int32  `json:"replicas" yaml:"replicas"`
	Phase    string `json:"phase" yaml:"phase"`
	SpecHash string `json:"specHash,omitempty" yaml:"specHash,omitempty"`
	Revision string `json:"revision,omitempty" yaml:"revision,omitempty"`
	Message  string `json:"message,omitempty" yaml:"message,omitempty"`
}

// Links are the endpoints used to deep-link an action into another system.
type Links struct {
	Identity string `json:"identity,omitempty" yaml:"identity,omitempty"`
	Forge    string `json:"forge,omitempty" yaml:"forge,omitempty"`
}

// Room is the chat surface of a scope.
type Room struct {
	Name    string   `json:"name" yaml:"name"`
	Alias   string   `json:"alias,omitempty" yaml:"alias,omitempty"`
	Phase   string   `json:"phase" yaml:"phase"`
	Invited []string `json:"invited,omitempty" yaml:"invited,omitempty"`
	Message string   `json:"message,omitempty" yaml:"message,omitempty"`
}
