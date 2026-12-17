package kube

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"chainee.org/chainee/web/internal/core"
)

// Writing to a namespace, as the person. Nothing here chooses an identity: the
// caller's token is the only one used, so the cluster's RBAC is the authorisation.

// path is the address of one resource of one kind in one project. A project is a
// namespace, so this is the only addressing there is.
func path(project, kind, name string) string {
	p := "/apis/factory.chainee.org/v1/namespaces/" + url.PathEscape(project) + "/" + url.PathEscape(kind)
	if name != "" {
		p += "/" + url.PathEscape(name)
	}
	return p
}

// CreateMember writes one membership. The name the member got is returned, because
// two people can share a local part across domains and the store may have had to
// append a suffix.
func (c *Client) CreateMember(ctx context.Context, s core.Session, project string, m core.Member) (string, error) {
	body := object{
		APIVersion: "factory.chainee.org/v1",
		Kind:       "Member",
		Metadata:   metadata{Name: m.Name},
		Spec: map[string]any{
			// the console adds people, never agents: a principal's type is what we are,
			// and the platform's own actors are created by the operator
			"principal": map[string]any{"handle": m.Handle, "type": "human"},
			"role":      m.Role,
		},
	}
	var out struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	if err := c.do(ctx, "POST", path(project, "members", ""), s.AccessToken, body, &out); err != nil {
		// a taken name gets a suffix: the person is who they are, the name is only
		// where the object lives
		if strings.Contains(err.Error(), " 409 ") {
			if name, ok := c.createWithSuffix(ctx, s, project, "members", m.Name, body); ok {
				return name, nil
			}
		}
		return "", translate(err)
	}
	return out.Metadata.Name, nil
}

// createWithSuffix retries with -2, -3 … so two people called mary.jane in different
// domains can both be in one project.
func (c *Client) createWithSuffix(ctx context.Context, s core.Session, project, kind, name string, body object) (string, bool) {
	for i := 2; i <= 20; i++ {
		candidate := name + "-" + strconv.Itoa(i)
		copied := body
		copied.Metadata = metadata{Name: candidate}
		var out struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if err := c.do(ctx, "POST", path(project, kind, ""), s.AccessToken, copied, &out); err == nil {
			return out.Metadata.Name, true
		} else if !strings.Contains(err.Error(), " 409 ") {
			return "", false
		}
	}
	return "", false
}

// SetMemberRole replaces the role on an existing membership.
//
// Read, change one field, write: a PATCH with a merge would be shorter, but the
// operator rebinds access from this field and a lost update here means somebody
// keeps powers they were demoted from.
func (c *Client) SetMemberRole(ctx context.Context, s core.Session, project, name, role string) (string, error) {
	var existing object
	if err := c.do(ctx, "GET", path(project, "members", name), s.AccessToken, nil, &existing); err != nil {
		return "", translate(err)
	}
	existing.Spec["role"] = role
	if err := c.do(ctx, "PUT", path(project, "members", name), s.AccessToken, existing, nil); err != nil {
		return "", translate(err)
	}
	return name, nil
}

// CreateRepository writes one repository.
func (c *Client) CreateRepository(ctx context.Context, s core.Session, project string, r core.Repository) error {
	spec := map[string]any{"mode": r.Mode}
	if r.URL != "" {
		spec["url"] = r.URL
	}
	body := object{
		APIVersion: "factory.chainee.org/v1",
		Kind:       "Repository",
		Metadata:   metadata{Name: r.Name},
		Spec:       spec,
	}
	if err := c.do(ctx, "POST", path(project, "repositories", ""), s.AccessToken, body, nil); err != nil {
		return translate(err)
	}
	return nil
}

// CreateAgent writes one agent: a behaviour, an execution, and its powers.
func (c *Client) CreateAgent(ctx context.Context, s core.Session, project string, a core.Agent) error {
	spec := map[string]any{"template": a.Template, "harness": a.Harness}
	if len(a.Capabilities) > 0 {
		// a []string, not []any: JSON encodes both the same, but the type says what
		// the field means
		spec["capabilities"] = a.Capabilities
	}
	body := object{
		APIVersion: "factory.chainee.org/v1",
		Kind:       "Agent",
		Metadata:   metadata{Name: a.Name},
		Spec:       spec,
	}
	if err := c.do(ctx, "POST", path(project, "agents", ""), s.AccessToken, body, nil); err != nil {
		return translate(err)
	}
	return nil
}

// CreateBudget declares one budget. An absent amount is written as an absent field,
// which the cluster reads as unlimited; a present zero stays a zero.
func (c *Client) CreateBudget(ctx context.Context, s core.Session, project string, b core.Budget) error {
	spec := map[string]any{"policy": b.Policy}
	if b.Amount != nil {
		spec["amount"] = *b.Amount
	}
	if b.Unit != "" {
		spec["unit"] = b.Unit
	}
	for field, v := range map[string]*float64{"weekly": b.Weekly, "monthly": b.Monthly, "yearly": b.Yearly} {
		if v != nil {
			spec[field] = *v
		}
	}
	body := object{
		APIVersion: "factory.chainee.org/v1",
		Kind:       "Budget",
		Metadata:   metadata{Name: b.Name},
		Spec:       spec,
	}
	if err := c.do(ctx, "POST", path(project, "budgets", ""), s.AccessToken, body, nil); err != nil {
		return translate(err)
	}
	return nil
}

// SetBudget replaces the amount and the policy of an existing budget, read first so
// nothing else in the spec is lost.
// SetBudgetFull replaces the amount, the policy, the unit and the money fields of
// an existing budget, read first so nothing else in the spec is lost. Absent money
// fields are left alone: a project that declared none keeps its declaration of
// unlimited.
func (c *Client) SetBudgetFull(ctx context.Context, s core.Session, project, name string, amount *int64, policy, unit string, weekly, monthly, yearly *float64) error {
	var existing object
	if err := c.do(ctx, "GET", path(project, "budgets", name), s.AccessToken, nil, &existing); err != nil {
		return translate(err)
	}
	if existing.Spec == nil {
		existing.Spec = map[string]any{}
	}
	existing.Spec["policy"] = policy
	if amount == nil {
		delete(existing.Spec, "amount")
	} else {
		existing.Spec["amount"] = *amount
	}
	if unit == "" {
		delete(existing.Spec, "unit")
	} else {
		existing.Spec["unit"] = unit
	}
	for field, v := range map[string]*float64{"weekly": weekly, "monthly": monthly, "yearly": yearly} {
		if v == nil {
			delete(existing.Spec, field)
		} else {
			existing.Spec[field] = *v
		}
	}
	if err := c.do(ctx, "PUT", path(project, "budgets", name), s.AccessToken, existing, nil); err != nil {
		return translate(err)
	}
	return nil
}

func (c *Client) SetBudget(ctx context.Context, s core.Session, project, name string, amount *int64, policy string) error {
	var existing object
	if err := c.do(ctx, "GET", path(project, "budgets", name), s.AccessToken, nil, &existing); err != nil {
		return translate(err)
	}
	if existing.Spec == nil {
		existing.Spec = map[string]any{}
	}
	existing.Spec["policy"] = policy
	if amount == nil {
		delete(existing.Spec, "amount")
	} else {
		existing.Spec["amount"] = *amount
	}
	// the money fields are set the same way: absent stays absent, so a project
	// that declared none keeps its declaration of unlimited
	if money, ok := existing.Spec["money"].(map[string]any); ok {
		for _, field := range []string{"weekly", "monthly", "yearly"} {
			if v, ok := money[field].(float64); ok {
				existing.Spec[field] = v
			}
		}
	}
	if err := c.do(ctx, "PUT", path(project, "budgets", name), s.AccessToken, existing, nil); err != nil {
		return translate(err)
	}
	return nil
}

// DeleteObject removes one object of one kind, and nothing that belongs to it. The
// namespace is not one of the kinds: deleting a namespace would take every agent,
// clone and volume with it.
func (c *Client) DeleteObject(ctx context.Context, s core.Session, project, kind, name string) error {
	if err := c.do(ctx, "DELETE", path(project, kind, name), s.AccessToken, nil, nil); err != nil {
		return translate(err)
	}
	return nil
}

// object is the shape every envelope has. Spec is left open because each kind has
// its own, and the console writes only the fields it means to set.
type object struct {
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	Metadata   metadata       `json:"metadata"`
	Spec       map[string]any `json:"spec,omitempty"`
}

type metadata struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace,omitempty"`
	Labels    map[string]string `json:"labels,omitempty"`
	// ResourceVersion is carried back on every read. A write without it is refused as
	// stale, which is the cluster's way of stopping two people from silently
	// overwriting each other's change.
	ResourceVersion string `json:"resourceVersion,omitempty"`
}
