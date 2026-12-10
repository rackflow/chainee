package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	chaineev1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/cli/internal/platform"
	"chainee.org/chainee/cli/internal/resource"
)

func newTeamCmd() *cobra.Command {
	return noun("team", []string{"teams"},
		"Manage teams (the tenancy unit above projects)",
		newTeamAddCmd(), newTeamListCmd(), newTeamRemoveCmd())
}

func newTeamAddCmd() *cobra.Command {
	var format, owner string
	c := &cobra.Command{
		Use:     "add <team>",
		Aliases: []string{"create"},
		Short:   "Create a team with an owner",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if owner == "" {
				return fmt.Errorf("--owner is required: the person responsible for the team")
			}
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			team := &chaineev1.Team{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Team"},
				ObjectMeta: metav1.ObjectMeta{Name: args[0]},
				Spec:       chaineev1.TeamSpec{Owner: chaineev1.Principal{Type: "human", Handle: owner}},
			}
			results, err := resource.Applier{Client: pc}.ApplyObjects(context.Background(), team)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	c.Flags().StringVar(&owner, "owner", "", "handle of the person responsible for the team")
	return c
}

func newTeamListCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List teams",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			var l chaineev1.TeamList
			if err := pc.List(context.Background(), &l); err != nil {
				return err
			}
			var rows []tuple
			for _, t := range l.Items {
				rows = append(rows, tuple{
					"name": t.Name, "owner": t.Spec.Owner.Handle, "phase": phase(t.Status.Phase),
				})
			}
			return printList(c, format, []string{"NAME", "OWNER", "PHASE"}, rows)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func newTeamRemoveCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "remove <team>",
		Aliases: []string{"rm", "delete"},
		Short:   "Remove a team (projects are not touched)",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			team := &chaineev1.Team{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Team"},
				ObjectMeta: metav1.ObjectMeta{Name: args[0]},
			}
			results, err := resource.Deleter{Client: pc}.DeleteObjects(context.Background(), team)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

var _ = platform.PlatformNamespace
