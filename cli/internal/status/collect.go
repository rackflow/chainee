package status

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	chaineev1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/cli/internal/platform"
)

// Collector gathers a Report from the platform API.
type Collector struct {
	Client    *platform.Client
	Namespace string // empty means every namespace
}

// Collect builds the report.
func (c Collector) Collect(ctx context.Context) (*Report, error) {
	var projects chaineev1.ProjectList
	if err := c.Client.List(ctx, &projects, c.listOptions()...); err != nil {
		// Asking for everything when you may only see one namespace is not an
		// error worth failing on: an account scoped to a project - an agent's,
		// for instance - should get that project rather than a refusal.
		if c.Namespace == "" && apierrors.IsForbidden(err) {
			if ns := inClusterNamespace(); ns != "" {
				c.Namespace = ns
				if err := c.Client.List(ctx, &projects, c.listOptions()...); err != nil {
					return nil, fmt.Errorf("list projects: %w", err)
				}
			} else {
				return nil, fmt.Errorf("list projects: %w", err)
			}
		} else {
			return nil, fmt.Errorf("list projects: %w", err)
		}
	}
	links := c.links(ctx)
	report := &Report{}
	sort.Slice(projects.Items, func(i, j int) bool { return projects.Items[i].Name < projects.Items[j].Name })
	for _, p := range projects.Items {
		proj := Project{
			Name:      p.Name,
			Namespace: p.Namespace,
			Phase:     phase(p.Status.Phase),
			Message:   p.Status.Message,
			Action:    projectAction(p),
		}
		for _, m := range c.members(ctx, p.Namespace) {
			proj.Members = append(proj.Members, Member{
				Name:    m.Name,
				Handle:  m.Spec.Principal.Handle,
				Phase:   phase(m.Status.Phase),
				Message: m.Status.Message,
				Action:  memberAction(m, p.Namespace, links),
			})
		}
		for _, r := range c.repositories(ctx, p.Namespace) {
			proj.Repositories = append(proj.Repositories, Repository{
				Name:     r.Name,
				FullName: r.Status.FullName,
				Mode:     r.Spec.Mode,
				Phase:    phase(r.Status.Phase),
				Message:  r.Status.Message,
			})
		}
		for _, a := range c.agents(ctx, p.Namespace) {
			proj.Agents = append(proj.Agents, Agent{
				Name:     a.Name,
				Template: a.Spec.Template,
				Replicas: a.Spec.Replicas,
				Phase:    phase(a.Status.Phase),
				SpecHash: a.Status.SpecHash,
				Revision: a.Status.Revision,
				Message:  a.Status.Message,
			})
		}
		for _, rm := range c.rooms(ctx, p.Namespace) {
			proj.Rooms = append(proj.Rooms, Room{
				Name: rm.Name, Alias: rm.Status.Alias, Phase: phase(rm.Status.Phase),
				Invited: rm.Status.Invited, Message: rm.Status.Message,
			})
		}
		report.Projects = append(report.Projects, proj)
	}
	return report, nil
}

func (c Collector) listOptions() []client.ListOption {
	if c.Namespace == "" {
		return nil
	}
	return []client.ListOption{client.InNamespace(c.Namespace)}
}

func (c Collector) members(ctx context.Context, ns string) []chaineev1.Member {
	var l chaineev1.MemberList
	if err := c.Client.List(ctx, &l, client.InNamespace(ns)); err != nil {
		return nil
	}
	sort.Slice(l.Items, func(i, j int) bool { return l.Items[i].Name < l.Items[j].Name })
	return l.Items
}

func (c Collector) repositories(ctx context.Context, ns string) []chaineev1.Repository {
	var l chaineev1.RepositoryList
	if err := c.Client.List(ctx, &l, client.InNamespace(ns)); err != nil {
		return nil
	}
	sort.Slice(l.Items, func(i, j int) bool { return l.Items[i].Name < l.Items[j].Name })
	return l.Items
}

func (c Collector) rooms(ctx context.Context, ns string) []chaineev1.Room {
	var l chaineev1.RoomList
	if err := c.Client.List(ctx, &l, client.InNamespace(ns)); err != nil {
		return nil
	}
	sort.Slice(l.Items, func(i, j int) bool { return l.Items[i].Name < l.Items[j].Name })
	return l.Items
}

func (c Collector) agents(ctx context.Context, ns string) []chaineev1.Agent {
	var l chaineev1.AgentList
	if err := c.Client.List(ctx, &l, client.InNamespace(ns)); err != nil {
		return nil
	}
	sort.Slice(l.Items, func(i, j int) bool { return l.Items[i].Name < l.Items[j].Name })
	return l.Items
}

// links reads the identity and forge endpoints from the providers, so a report
// can point at where an action happens.
func (c Collector) links(ctx context.Context) Links {
	var l chaineev1.ProviderList
	if err := c.Client.List(ctx, &l, client.InNamespace(platform.PlatformNamespace)); err != nil {
		return Links{}
	}
	var out Links
	for _, p := range l.Items {
		switch p.Spec.Capability {
		case "identity":
			out.Identity = strings.TrimRight(p.Spec.Endpoint, "/")
		case "forge":
			out.Forge = strings.TrimRight(p.Spec.Endpoint, "/")
		}
	}
	return out
}

func phase(p chaineev1.Phase) string {
	if p == "" {
		return string(chaineev1.PhasePending)
	}
	return string(p)
}

func projectAction(p chaineev1.Project) string {
	if p.Status.Phase == chaineev1.PhaseReady {
		return ""
	}
	return p.Status.Message
}

// memberAction turns the operator's reason into a verb plus a link.
func memberAction(m chaineev1.Member, project string, links Links) string {
	msg := m.Status.Message
	switch {
	case strings.Contains(msg, "unknown principal"):
		return fmt.Sprintf("create %s in the directory%s", m.Spec.Principal.Handle,
			link(links.Identity, "/if/admin/#/identity/user"))
	case strings.Contains(msg, "is not in"):
		return fmt.Sprintf("add %s to group %s-devs%s", m.Spec.Principal.Handle, project,
			link(links.Identity, "/if/admin/#/identity/group"))
	case strings.Contains(msg, "directory group"):
		return fmt.Sprintf("create group %s-devs in the directory%s", project,
			link(links.Identity, "/if/admin/#/identity/group"))
	case strings.Contains(msg, "awaiting first"):
		return fmt.Sprintf("sign in once at the forge%s", link(links.Forge, "/user/login"))
	}
	if m.Status.Phase == chaineev1.PhaseReady {
		return ""
	}
	return msg
}

func link(base, path string) string {
	if base == "" {
		return ""
	}
	return " -> " + base + path
}

// inClusterNamespace is the namespace of the pod we run in, so a scoped identity
// gets its own project when it asks for all of them.
func inClusterNamespace() string {
	b, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
