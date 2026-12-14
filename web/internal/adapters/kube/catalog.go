package kube

import (
	"context"

	"chainee.org/chainee/web/internal/core"
)

// Catalog lists the templates and harnesses a project may choose from.
//
// Read with the service account: they live in factory-system, where a project member
// has no access, and they are not secrets — they are the platform's own menu. It is
// the only read the console makes as itself on behalf of a person, and it decides
// nothing: the person still cannot create an agent the cluster refuses.
func (c *Client) Catalog(ctx context.Context) (core.Catalog, error) {
	var out core.Catalog

	var templates struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Model string         `json:"model"`
				Specs []core.SpecRef `json:"specs"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := c.do(ctx, "GET", "/apis/factory.chainee.org/v1/templates", c.saToken, nil, &templates); err != nil {
		return core.Catalog{}, err
	}
	for _, t := range templates.Items {
		out.Templates = append(out.Templates, core.CatalogEntry{
			Name: t.Metadata.Name, Detail: t.Spec.Model, Model: t.Spec.Model, Specs: t.Spec.Specs,
		})
	}

	var harnesses struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Session string `json:"session"`
				Runtime string `json:"runtime"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := c.do(ctx, "GET", "/apis/factory.chainee.org/v1/harnesses", c.saToken, nil, &harnesses); err != nil {
		return core.Catalog{}, err
	}
	for _, h := range harnesses.Items {
		session := h.Spec.Session
		if session == "" {
			session = "shell"
		}
		out.Harnesses = append(out.Harnesses, core.CatalogEntry{Name: h.Metadata.Name, Detail: session})
	}
	return out, nil
}
