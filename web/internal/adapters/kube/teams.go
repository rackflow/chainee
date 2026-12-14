package kube

import (
	"context"

	"chainee.org/chainee/web/internal/core"
)

// Teams is the cluster's tenant list. A team is a tenant, not a namespace: it has
// no namespace of its own, so it lives at the cluster root and the read uses the
// server's identity — the same shape the member list takes, because "what tenants
// exist" is the platform's question, not one person's permission.
func (c *Client) ListTeams(ctx context.Context, s core.Session) ([]core.Team, error) {
	var out struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Owner struct {
					Handle string `json:"handle"`
				} `json:"owner"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := c.do(ctx, "GET", "/apis/factory.chainee.org/v1/teams", c.saToken, nil, &out); err != nil {
		return nil, err
	}
	teams := make([]core.Team, 0, len(out.Items))
	for _, item := range out.Items {
		teams = append(teams, core.Team{Name: item.Metadata.Name, Owner: item.Spec.Owner.Handle})
	}
	return teams, nil
}

// CreateTeam writes one tenant: a name, and the person who owns it.
func (c *Client) CreateTeam(ctx context.Context, s core.Session, t core.NewTeam) error {
	body := object{
		APIVersion: "factory.chainee.org/v1",
		Kind:       "Team",
		Metadata:   metadata{Name: t.Name},
		Spec: map[string]any{
			"owner": map[string]any{"type": "human", "handle": t.Owner},
		},
	}
	if err := c.do(ctx, "POST", "/apis/factory.chainee.org/v1/teams", s.AccessToken, body, nil); err != nil {
		return translate(err)
	}
	return nil
}
