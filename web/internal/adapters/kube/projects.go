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
