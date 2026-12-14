// Package kube is the console's adapter over the Kubernetes API.
//
// It speaks HTTP directly rather than through client-go, because every call carries
// a different identity: the service account for discovery, the person's token for
// the questions about them. Wiring that through a client's transport would be more
// code than the two calls it makes.
package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"chainee.org/chainee/web/internal/core"
)

// Client reads what exists (as the service account) and asks what a person may see
// (as that person).
type Client struct {
	base    string
	saToken string
	http    *http.Client
}

// New builds a client against the API server at base. A nil *http.Client means the
// default one, so a caller that has no opinion about transport does not have to make
// one up.
func New(base, saToken string, h *http.Client) *Client {
	if h == nil {
		h = http.DefaultClient
	}
	return &Client{base: strings.TrimRight(base, "/"), saToken: saToken, http: h}
}

// membersResponse is the shape the API returns for a list. Only the fields the
// console reads are declared; the rest is ignored on purpose, so an upstream field
// being added or renamed does not break the menu.
type membersResponse struct {
	Items []struct {
		Metadata struct {
			Namespace string `json:"namespace"`
			Name      string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			Principal struct {
				Handle string `json:"handle"`
			} `json:"principal"`
		} `json:"spec"`
	} `json:"items"`
}

// Members lists every membership in the cluster, with the service account's token.
//
// One request, not one per project: the filter that decides what a given person may
// see happens in the core, with their own token, and this call only supplies the
// facts it filters.
func (c *Client) Members(ctx context.Context) ([]core.Membership, error) {
	var out membersResponse
	if err := c.do(ctx, "GET", "/apis/factory.chainee.org/v1/members", c.saToken, nil, &out); err != nil {
		return nil, err
	}
	members := make([]core.Membership, 0, len(out.Items))
	for _, item := range out.Items {
		members = append(members, core.Membership{
			Namespace: item.Metadata.Namespace,
			Email:     item.Spec.Principal.Handle,
		})
	}
	return members, nil
}

// AdminMembers lists every membership in the cluster with the server's identity,
// enriched with the role each holds: the directory's own record of who is where,
// which is what the administration view is built from.
func (c *Client) AdminMembers(ctx context.Context) ([]core.AdminMember, error) {
	var out struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Principal struct {
					Handle string `json:"handle"`
				} `json:"principal"`
				Role string `json:"role"`
			} `json:"spec"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := c.do(ctx, "GET", "/apis/factory.chainee.org/v1/members", c.saToken, nil, &out); err != nil {
		return nil, err
	}
	members := make([]core.AdminMember, 0, len(out.Items))
	for _, item := range out.Items {
		members = append(members, core.AdminMember{
			Project: item.Metadata.Namespace,
			Name:    item.Metadata.Name,
			Handle:  item.Spec.Principal.Handle,
			Role:    item.Spec.Role,
			Phase:   item.Status.Phase,
		})
	}
	return members, nil
}

// CanRead asks the cluster whether this person may see one project, using their own
// token. The answer is the cluster's; nothing here decides.
func (c *Client) CanRead(ctx context.Context, s core.Session, namespace string) (bool, error) {
	review := map[string]any{
		"apiVersion": "authorization.k8s.io/v1",
		"kind":       "SelfSubjectAccessReview",
		"spec": map[string]any{"resourceAttributes": map[string]any{
			"group":     "factory.chainee.org",
			"resource":  "projects",
			"namespace": namespace,
			"verb":      "get",
		}},
	}
	var out struct {
		Status struct {
			Allowed bool `json:"allowed"`
		} `json:"status"`
	}
	if err := c.do(ctx, "POST", "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews", s.AccessToken, review, &out); err != nil {
		// "could not ask" is not "no": an outage must not empty the menu silently,
		// and must never be mistaken for permission
		return false, err
	}
	return out.Status.Allowed, nil
}

// do performs one call and decodes the answer, turning an unexpected status into an
// error that names it.
func (c *Client) do(ctx context.Context, method, path, token string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s %s: %w", method, path, err)
		}
		rdr = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("%s %s: reading the body: %w", method, path, err)
	}
	// 2xx is success: Kubernetes answers 200, 201 and 202 depending on the verb and
	// whether the object was admitted asynchronously
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, truncate(payload, 200))
	}
	if out == nil || len(payload) == 0 {
		return nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("%s %s: decoding: %w", method, path, err)
	}
	return nil
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "…"
}
