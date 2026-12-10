package cmd

import (
	"context"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	chaineev1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/cli/internal/resource"
)

func newAgentCmd() *cobra.Command {
	return noun("agent", []string{"agents"},
		"Manage the agents of a project",
		newAgentAddCmd(), newAgentListCmd(), newAgentRemoveCmd())
}

func newAgentAddCmd() *cobra.Command {
	var format, template, harness string
	var replicas int32
	c := &cobra.Command{
		Use:     "add <agent> <project>",
		Aliases: []string{"create"},
		Short:   "Add an agent to a project",
		Long: `Add an agent to a project.

The template says what the agent is made of; the harness says how it runs. One
behaviour can be used by several agents with different resources.`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			agent := &chaineev1.Agent{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Agent"},
				ObjectMeta: metav1.ObjectMeta{Name: args[0], Namespace: args[1]},
				Spec: chaineev1.AgentSpec{
					Template: template, Harness: harness, Replicas: replicas,
				},
			}
			results, err := resource.Applier{Client: pc}.ApplyObjects(context.Background(), agent)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	c.Flags().StringVar(&template, "template", "code-worker", "template: what the agent is made of")
	c.Flags().StringVar(&harness, "harness", "standard", "harness: how the agent runs")
	c.Flags().Int32Var(&replicas, "replicas", 1, "how many sessions")
	return c
}

func newAgentListCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "list [project]",
		Aliases: []string{"ls"},
		Short:   "List agents, optionally only in one project",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			var l chaineev1.AgentList
			var opts []client.ListOption
			if len(args) == 1 {
				opts = append(opts, client.InNamespace(args[0]))
			}
			if err := pc.List(context.Background(), &l, opts...); err != nil {
				return err
			}
			var rows []tuple
			for _, a := range l.Items {
				rows = append(rows, tuple{
					"name": a.Name, "project": a.Namespace, "template": a.Spec.Template,
					"harness": a.Spec.Harness, "phase": phase(a.Status.Phase),
					"revision": a.Status.Revision,
				})
			}
			return printList(c, format, []string{"NAME", "PROJECT", "TEMPLATE", "HARNESS", "PHASE", "REVISION"}, rows)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func newAgentRemoveCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "remove <agent> <project>",
		Aliases: []string{"rm", "delete"},
		Short:   "Remove an agent from a project (its workspace volume is kept)",
		Args:    cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			agent := &chaineev1.Agent{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Agent"},
				ObjectMeta: metav1.ObjectMeta{Name: args[0], Namespace: args[1]},
			}
			results, err := resource.Deleter{Client: pc}.DeleteObjects(context.Background(), agent)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}
