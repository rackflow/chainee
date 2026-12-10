package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	chaineev1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/cli/internal/resource"
)

func newProjectCmd() *cobra.Command {
	return noun("project", []string{"projects"},
		"Manage projects",
		newProjectAddCmd(), newProjectListCmd(), newProjectShowCmd(), newProjectRemoveCmd())
}

func newProjectAddCmd() *cobra.Command {
	var format, team, owner string
	c := &cobra.Command{
		Use:     "add <project>",
		Aliases: []string{"create"},
		Short:   "Create a project: its namespace and its project object",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := args[0]
			if team == "" {
				team = name
			}
			if owner == "" {
				return fmt.Errorf("--owner is required: the person responsible for the project")
			}
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			ctx := context.Background()
			// the team is the tenancy above the project: create it when the
			// project names its own, otherwise insist it exists
			var teamObj chaineev1.Team
			err = pc.Get(ctx, types.NamespacedName{Name: team}, &teamObj)
			if apierrors.IsNotFound(err) {
				if team != name {
					return fmt.Errorf("team %q does not exist: create it with `chainee team add %s --owner %s`",
						team, team, owner)
				}
				created := &chaineev1.Team{
					TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Team"},
					ObjectMeta: metav1.ObjectMeta{Name: team},
					Spec:       chaineev1.TeamSpec{Owner: chaineev1.Principal{Type: "human", Handle: owner}},
				}
				if _, err := (resource.Applier{Client: pc}).ApplyObjects(ctx, created); err != nil {
					return fmt.Errorf("create team %s: %w", team, err)
				}
			} else if err != nil {
				return err
			}
			// a project lives in its own namespace; create it first so the
			// project object has somewhere to land
			ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
				Name:   name,
				Labels: map[string]string{"factory/team": team, "factory/managed": "true"},
			}}
			if err := pc.Create(ctx, ns); err != nil && !apierrors.IsAlreadyExists(err) {
				return fmt.Errorf("create namespace %s: %w", name, err)
			}
			project := &chaineev1.Project{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Project"},
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: name},
				Spec: chaineev1.ProjectSpec{
					Team:  team,
					Owner: chaineev1.Principal{Type: "human", Handle: owner},
				},
			}
			results, err := resource.Applier{Client: pc}.ApplyObjects(ctx, project)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	c.Flags().StringVar(&team, "team", "", "team the project belongs to (default: the project name)")
	c.Flags().StringVar(&owner, "owner", "", "handle of the person responsible for the project")
	return c
}

func newProjectListCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List projects",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			var l chaineev1.ProjectList
			if err := pc.List(context.Background(), &l); err != nil {
				return err
			}
			var rows []tuple
			for _, p := range l.Items {
				rows = append(rows, tuple{
					"name": p.Name, "team": p.Spec.Team, "owner": p.Spec.Owner.Handle,
					"phase": phase(p.Status.Phase), "message": p.Status.Message,
				})
			}
			return printList(c, format, []string{"NAME", "TEAM", "OWNER", "PHASE", "MESSAGE"}, rows)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func newProjectShowCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "show <project>",
		Aliases: []string{"get", "status"},
		Short:   "Show one project with its people, repositories and agents",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runStatusFor(c, args[0], format)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func newProjectRemoveCmd() *cobra.Command {
	var format string
	var keepNamespace bool
	c := &cobra.Command{
		Use:     "remove <project>",
		Aliases: []string{"rm", "delete"},
		Short:   "Remove a project (objects first, then the namespace unless --keep-namespace)",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			project := &chaineev1.Project{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Project"},
				ObjectMeta: metav1.ObjectMeta{Name: args[0], Namespace: args[0]},
			}
			results, err := resource.Deleter{Client: pc}.DeleteObjects(context.Background(), project)
			if err != nil {
				return err
			}
			if !keepNamespace {
				ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: args[0]}}
				more, err := resource.Deleter{Client: pc}.DeleteObjects(context.Background(), ns)
				if err != nil {
					return err
				}
				results = append(results, more...)
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	c.Flags().BoolVar(&keepNamespace, "keep-namespace", false, "keep the namespace")
	return c
}

var _ = types.NamespacedName{}
var _ client.Client
