package core

import (
	"context"
	"fmt"
	"strings"
)

// AgentDetail is one agent, as the console shows it: what it is made of, what it
// may do, and where it is running.
type AgentDetail struct {
	Name     string `json:"name"`
	Template string `json:"template"`
	Harness  string `json:"harness"`
	Phase    string `json:"phase"`
	Message  string `json:"message,omitempty"`
	Revision string `json:"revision,omitempty"`
	SpecHash string `json:"specHash,omitempty"`
	SSHPort  int32  `json:"sshPort,omitempty"`
	// TemplateSpecs are the rule layers the agent inherits from its template,
	// shown marked so the two sources are never confused. Not editable here:
	// editing the template is editing the company's word, elsewhere.
	TemplateSpecs []SpecRef `json:"templateSpecs"`
	// Specs are the agent's own layers, in precedence order after the template's.
	// Editable by a maintainer — and by an agent holding a capability that grants
	// it, which is why every change through here is recorded.
	Specs []SpecRef `json:"specs"`
}

// SpecEditor changes one agent's own rule layers. Made as the person, so a
// maintainer's rights and the audit trail both apply. AuditWriter is part of the
// interface for the same reason it is part of ProjectEditor: a change to what an
// agent runs under is exactly the change the trail exists for.
type SpecEditor interface {
	AuditWriter
	GetAgent(ctx context.Context, s Session, project, name string) (AgentDetail, error)
	SetAgentSpecs(ctx context.Context, s Session, project, name string, specs []SpecRef) error
}

// validateSpecRef refuses a layer the operator would only fail on later, before
// anything is sent to the cluster.
func validateSpecRef(r SpecRef) error {
	if r.Layer == "" {
		return fmt.Errorf("%w: a spec layer needs a name", ErrInvalid)
	}
	if !strings.Contains(r.URL, "://") {
		return fmt.Errorf("%w: layer %q has no URL", ErrInvalid, r.Layer)
	}
	return nil
}

// SetAgentSpecs replaces the agent's own layers with the given ones, in order.
// It is a whole-list replace, not a per-layer edit: the order is the precedence,
// and a list edited in place one layer at a time can be left in an order nobody
// meant. The console sends the full list it shows.
func SetAgentSpecs(ctx context.Context, s Session, store SpecEditor, project, name string, specs []SpecRef) (AgentDetail, error) {
	project, name = strings.TrimSpace(project), strings.TrimSpace(name)
	if !dnsLabel.MatchString(project) || len(project) > 63 {
		return AgentDetail{}, fmt.Errorf("%w: %q is not a project name", ErrInvalid, project)
	}
	if !dnsLabel.MatchString(name) || len(name) > 63 {
		return AgentDetail{}, fmt.Errorf("%w: %q is not an agent name", ErrInvalid, name)
	}
	seen := map[string]bool{}
	for i, r := range specs {
		if err := validateSpecRef(r); err != nil {
			return AgentDetail{}, fmt.Errorf("layer %d: %w", i+1, err)
		}
		// the layer name is the identity of a level: the same name twice has no
		// order between them, and the order is the whole meaning of the list
		if seen[r.Layer] {
			return AgentDetail{}, fmt.Errorf("%w: layer %q appears twice; name the levels once", ErrInvalid, r.Layer)
		}
		seen[r.Layer] = true
	}
	if err := store.SetAgentSpecs(ctx, s, project, name, specs); err != nil {
		return AgentDetail{}, err
	}
	names := make([]string, 0, len(specs))
	for _, r := range specs {
		names = append(names, r.Layer)
	}
	shown := strings.Join(names, ", ")
	if shown == "" {
		shown = "none: the template's behaviour alone"
	}
	if err := Record(ctx, s, store, project, "update", "agent", name, "spec layers: "+shown); err != nil {
		return AgentDetail{}, err
	}
	return store.GetAgent(ctx, s, project, name)
}

// ReadAgent reads one agent as the person.
func ReadAgent(ctx context.Context, s Session, store SpecEditor, project, name string) (AgentDetail, error) {
	project, name = strings.TrimSpace(project), strings.TrimSpace(name)
	if !dnsLabel.MatchString(project) || len(project) > 63 {
		return AgentDetail{}, fmt.Errorf("%w: %q is not a project name", ErrInvalid, project)
	}
	return store.GetAgent(ctx, s, project, name)
}
