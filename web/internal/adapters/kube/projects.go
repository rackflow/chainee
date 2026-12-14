package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"chainee.org/chainee/web/internal/core"
)

// projectResponse is the part of a Project object the console reads.
type projectResponse struct {
	Metadata struct {
		Name              string `json:"name"`
		Namespace         string `json:"namespace"`
		CreationTimestamp string `json:"creationTimestamp"`
	} `json:"metadata"`
	Spec struct {
		Team  string `json:"team"`
		Owner struct {
			Handle string `json:"handle"`
		} `json:"owner"`
	} `json:"spec"`
	Status struct {
		Phase   string `json:"phase"`
		Message string `json:"message"`
	} `json:"status"`
}

// List reads one project per namespace the caller is in. Bounded by membership,
// which is small, and every read is made as the person.
func (c *Client) List(ctx context.Context, s core.Session, namespaces []string) ([]core.Project, error) {
	projects := make([]core.Project, 0, len(namespaces))
	for _, ns := range namespaces {
		var out projectResponse
		path := "/apis/factory.chainee.org/v1/namespaces/" + url.PathEscape(ns) +
			"/projects/" + url.PathEscape(ns)
		err := c.do(ctx, "GET", path, s.AccessToken, nil, &out)
		if err != nil {
			if isNotFound(err) {
				// a namespace can exist before its project, or after it was removed
				continue
			}
			return nil, err
		}
		projects = append(projects, core.Project{
			Name:    out.Metadata.Name,
			Team:    out.Spec.Team,
			Owner:   out.Spec.Owner.Handle,
			Phase:   out.Status.Phase,
			Message: out.Status.Message,
		})
	}
	return projects, nil
}

// Create makes the namespace, then the project inside it.
//
// A project lives in its own namespace, so the namespace has to exist first: this is
// the one place the platform needs a permission it does not otherwise want. If the
// project cannot be created after the namespace was, the namespace is removed again
// so a failed request does not leave litter.
func (c *Client) Create(ctx context.Context, s core.Session, p core.NewProject) error {
	namespace := map[string]any{
		"apiVersion": "v1",
		"kind":       "Namespace",
		"metadata": map[string]any{
			"name":   p.Name,
			"labels": map[string]string{"factory/team": p.Team, "factory/managed": "true"},
		},
	}
	if err := c.do(ctx, "POST", "/api/v1/namespaces", s.AccessToken, namespace, nil); err != nil {
		return translate(err)
	}

	project := map[string]any{
		"apiVersion": "factory.chainee.org/v1",
		"kind":       "Project",
		"metadata":   map[string]any{"name": p.Name, "namespace": p.Name},
		"spec": map[string]any{
			"team":  p.Team,
			"owner": map[string]string{"type": "human", "handle": p.Owner},
		},
	}
	if err := c.do(ctx, "POST",
		"/apis/factory.chainee.org/v1/namespaces/"+url.PathEscape(p.Name)+"/projects",
		s.AccessToken, project, nil); err != nil {
		_ = c.do(ctx, "DELETE", "/api/v1/namespaces/"+url.PathEscape(p.Name), s.AccessToken, nil, nil)
		return translate(err)
	}

	// the creator is a member of what they created, or they would not see it: the
	// console lists projects through membership, so an owner without a Member is an
	// owner with an empty list
	member := map[string]any{
		"apiVersion": "factory.chainee.org/v1",
		"kind":       "Member",
		"metadata":   map[string]any{"name": "owner", "namespace": p.Name},
		"spec": map[string]any{
			"principal": map[string]string{"type": "human", "handle": p.Owner},
			"role":      "maintainer",
		},
	}
	if err := c.do(ctx, "POST",
		"/apis/factory.chainee.org/v1/namespaces/"+url.PathEscape(p.Name)+"/members",
		s.AccessToken, member, nil); err != nil {
		// undo the namespace: a project that failed to appear must not leave an
		// empty namespace behind, which would block the retry with "already exists"
		_ = c.do(ctx, "DELETE", "/api/v1/namespaces/"+url.PathEscape(p.Name), s.AccessToken, nil, nil)
		return translate(err)
	}
	return nil
}

// Delete removes the project object. The namespace stays, with everything in it:
// that is a decision for a person with admin rights, not a button in a list.
func (c *Client) Delete(ctx context.Context, s core.Session, name string) error {
	err := c.do(ctx, "DELETE",
		"/apis/factory.chainee.org/v1/namespaces/"+url.PathEscape(name)+"/projects/"+url.PathEscape(name),
		s.AccessToken, nil, nil)
	if err != nil {
		return translate(err)
	}
	return nil
}

// translate turns a status code into the error the core and the UI speak in, so the
// HTTP layer never has to parse a message.
func translate(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, " 409 "), strings.Contains(msg, "AlreadyExists"):
		return fmt.Errorf("%w: %s", core.ErrExists, lastField(msg))
	case strings.Contains(msg, " 404 "), strings.Contains(msg, "NotFound"):
		return fmt.Errorf("%w: %s", core.ErrNotFound, lastField(msg))
	case strings.Contains(msg, " 403 "), strings.Contains(msg, "Forbidden"):
		return fmt.Errorf("%w: %s", core.ErrForbidden, lastField(msg))
	case strings.Contains(msg, " 422 "), strings.Contains(msg, " 400 "), strings.Contains(msg, "Invalid"):
		return fmt.Errorf("%w: %s", core.ErrInvalid, lastField(msg))
	}
	return err
}

func isNotFound(err error) bool {
	return strings.Contains(err.Error(), " 404 ") || strings.Contains(err.Error(), "NotFound")
}

// lastField pulls the API's own explanation out of a decoded status, so the message a
// person reads is Kubernetes', not a paraphrase of it.
func lastField(msg string) string {
	var out struct {
		Message string `json:"message"`
	}
	if i := strings.Index(msg, "{"); i >= 0 {
		if err := json.Unmarshal([]byte(msg[i:]), &out); err == nil && out.Message != "" {
			return out.Message
		}
	}
	return strings.TrimSpace(msg)
}

// listOf reads one namespaced collection and returns its items as raw maps, so the
// caller can pick fields without a struct per kind.
func (c *Client) listOf(ctx context.Context, token, namespace, resource string) ([]map[string]any, error) {
	var out struct {
		Items []map[string]any `json:"items"`
	}
	path := "/apis/factory.chainee.org/v1/namespaces/" + url.PathEscape(namespace) + "/" + resource
	if err := c.do(ctx, "GET", path, token, nil, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// Get reads one project and the objects in its namespace.
//
// Six reads: the project, then one list per kind. They are separate because they are
// separate kinds, and a project with no agents is not an error.
func (c *Client) Get(ctx context.Context, s core.Session, name string) (core.ProjectDetail, error) {
	var out projectResponse
	err := c.do(ctx, "GET",
		"/apis/factory.chainee.org/v1/namespaces/"+url.PathEscape(name)+"/projects/"+url.PathEscape(name),
		s.AccessToken, nil, &out)
	if err != nil {
		return core.ProjectDetail{}, translate(err)
	}
	detail := core.ProjectDetail{
		Project: core.Project{
			Name: out.Metadata.Name, Team: out.Spec.Team, Owner: out.Spec.Owner.Handle,
			Phase: out.Status.Phase, Message: out.Status.Message,
		},
	}

	for _, kind := range []struct {
		resource string
		into     func([]map[string]any)
	}{
		{"members", func(items []map[string]any) {
			for _, i := range items {
				detail.Members = append(detail.Members, core.MemberRow{
					Name:   str(i, "metadata", "name"),
					Handle: str(i, "spec", "principal", "handle"),
					Role:   str(i, "spec", "role"),
					Phase:  str(i, "status", "phase"),
					// without it, a member waiting for a first sign-in is a Pending row
					// with no reason beside it
					Message: str(i, "status", "message"),
				})
			}
		}},
		{"repositories", func(items []map[string]any) {
			for _, i := range items {
				detail.Repositories = append(detail.Repositories, core.RepositoryRow{
					Name:     str(i, "metadata", "name"),
					Mode:     str(i, "spec", "mode"),
					FullName: str(i, "status", "fullName"),
					Upstream: str(i, "status", "upstream"),
					Phase:    str(i, "status", "phase"),
					Message:  str(i, "status", "message"),
				})
			}
		}},
		{"agents", func(items []map[string]any) {
			for _, i := range items {
				detail.Agents = append(detail.Agents, core.AgentRow{
					Name:     str(i, "metadata", "name"),
					Template: str(i, "spec", "template"),
					Harness:  str(i, "spec", "harness"),
					Phase:    str(i, "status", "phase"),
					Revision: str(i, "status", "revision"),
					SSHPort:  int32(num(i, "status", "sshPort")),
					Message:  str(i, "status", "message"),
				})
			}
		}},
		{"rooms", func(items []map[string]any) {
			for _, i := range items {
				detail.Rooms = append(detail.Rooms, core.RoomRow{
					Name:    str(i, "metadata", "name"),
					Alias:   str(i, "status", "alias"),
					RoomID:  str(i, "status", "roomId"),
					Phase:   str(i, "status", "phase"),
					Invited: len(list(i, "status", "invited")),
					Members: stringsOf(list(i, "status", "invited")),
				})
			}
		}},
		{"budgets", func(items []map[string]any) {
			for _, i := range items {
				row := core.BudgetRow{
					Name:        str(i, "metadata", "name"),
					Policy:      str(i, "spec", "policy"),
					Phase:       str(i, "status", "phase"),
					Consumption: int64(num(i, "status", "consumption")),
					Message:     str(i, "status", "message"),
					Unit:        str(i, "spec", "unit"),
				}
				// absent amount means unlimited, and it must stay absent: a zero here
				// would read as a project that may do nothing
				if v, ok := walk(i, "spec", "amount").(float64); ok {
					amount := int64(v)
					row.Amount = &amount
				}
				// the money fields are dollars per period; absent means the project
				// declared no money limit
				for field, dest := range map[string]**float64{
					"weekly": &row.Weekly, "monthly": &row.Monthly, "yearly": &row.Yearly,
				} {
					if v, ok := walk(i, "spec", field).(float64); ok {
						*dest = &v
					}
				}
				detail.Budgets = append(detail.Budgets, row)
			}
		}},
		{"agentcapabilities", func(items []map[string]any) {
			for _, i := range items {
				detail.Capabilities = append(detail.Capabilities, core.CapabilityRow{
					Name:  str(i, "metadata", "name"),
					Phase: str(i, "status", "phase"),
					Hash:  str(i, "status", "hash"),
				})
			}
		}},
	} {
		items, err := c.listOf(ctx, s.AccessToken, name, kind.resource)
		if err != nil {
			if isNotFound(err) {
				// a kind that is not served is not a project that cannot be read
				continue
			}
			return core.ProjectDetail{}, err
		}
		kind.into(items)
	}
	return detail, nil
}

// str walks a decoded object, returning "" when any step is missing: an absent field
// and an empty one mean the same thing here.
func str(obj map[string]any, path ...string) string {
	v := walk(obj, path...)
	s, _ := v.(string)
	return s
}

func num(obj map[string]any, path ...string) float64 {
	v, _ := walk(obj, path...).(float64)
	return v
}

func list(obj map[string]any, path ...string) []any {
	v, _ := walk(obj, path...).([]any)
	return v
}

func stringsOf(items []any) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func walk(obj map[string]any, path ...string) any {
	var cur any = obj
	for _, key := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[key]
	}
	return cur
}
