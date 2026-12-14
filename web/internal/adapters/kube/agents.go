package kube

import (
	"context"
	"net/url"

	"chainee.org/chainee/web/internal/core"
)

// The agent reads and the spec write, both as the person, against the agent
// object in the project's namespace.

// GetAgent reads one agent. The template's layers come from the template object
// in factory-system, read with the service account like the catalog: the agent
// does not carry them, and the console shows the two sources marked so nobody
// edits a copy thinking it is the original.
func (c *Client) GetAgent(ctx context.Context, s core.Session, project, name string) (core.AgentDetail, error) {
	var ag struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			Template string         `json:"template"`
			Harness  string         `json:"harness"`
			Specs    []core.SpecRef `json:"specs"`
		} `json:"spec"`
		Status struct {
			Phase    string `json:"phase"`
			Message  string `json:"message"`
			Revision string `json:"revision"`
			SpecHash string `json:"specHash"`
			SSHPort  int32  `json:"sshPort"`
		} `json:"status"`
	}
	path := "/apis/factory.chainee.org/v1/namespaces/" + url.PathEscape(project) + "/agents/" + url.PathEscape(name)
	if err := c.do(ctx, "GET", path, s.AccessToken, nil, &ag); err != nil {
		return core.AgentDetail{}, translate(err)
	}

	out := core.AgentDetail{
		Name:     ag.Metadata.Name,
		Template: ag.Spec.Template,
		Harness:  ag.Spec.Harness,
		Phase:    ag.Status.Phase,
		Message:  ag.Status.Message,
		Revision: ag.Status.Revision,
		SpecHash: ag.Status.SpecHash,
		SSHPort:  ag.Status.SSHPort,
		Specs:    []core.SpecRef{},
	}
	if ag.Spec.Specs != nil {
		out.Specs = ag.Spec.Specs
	}

	// the template's layers, marked as inherited
	tpl, err := c.Catalog(ctx)
	if err != nil {
		return core.AgentDetail{}, err
	}
	for _, t := range tpl.Templates {
		if t.Name == out.Template {
			out.TemplateSpecs = t.Specs
			break
		}
	}
	if out.TemplateSpecs == nil {
		out.TemplateSpecs = []core.SpecRef{}
	}
	return out, nil
}

// SetAgentSpecs replaces the agent's own layers. A merge-patch, not a put: the
// fields this console does not manage stay exactly as they are, and /spec/specs
// may be absent on an agent that has never had its own — a JSON-Patch replace on
// an absent key is a 422, a merge-patch sets it. Null in the merge means clear.
func (c *Client) SetAgentSpecs(ctx context.Context, s core.Session, project, name string, specs []core.SpecRef) error {
	if len(specs) == 0 {
		specs = []core.SpecRef{}
	}
	body := map[string]any{"spec": map[string]any{"specs": specs}}
	path := "/apis/factory.chainee.org/v1/namespaces/" + url.PathEscape(project) + "/agents/" + url.PathEscape(name)
	return c.mergePatch(ctx, path, s.AccessToken, body)
}
