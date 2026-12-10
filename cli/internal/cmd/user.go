package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	chaineev1 "chainee.org/chainee/api/v1"
	"chainee.org/chainee/cli/internal/resource"
)

func newUserCmd() *cobra.Command {
	return noun("user", []string{"users", "member", "members"},
		"Manage the people of a project",
		newUserAddCmd(), newUserListCmd(), newUserRemoveCmd())
}

func newUserAddCmd() *cobra.Command {
	var format string
	var role string
	c := &cobra.Command{
		Use:     "add <handle> <project>",
		Aliases: []string{"create"},
		Short:   "Add a person to a project",
		Args:    cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			handle, project := args[0], args[1]
			if !strings.Contains(handle, "@") {
				return fmt.Errorf("%q is not an identity handle (expected name@domain)", handle)
			}
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			member := &chaineev1.Member{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Member"},
				ObjectMeta: metav1.ObjectMeta{Name: strings.Split(handle, "@")[0], Namespace: project},
				Spec: chaineev1.MemberSpec{
					Principal: chaineev1.Principal{Type: "human", Handle: handle},
					Role:      role,
				},
			}
			results, err := resource.Applier{Client: pc}.ApplyObjects(context.Background(), member)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	c.Flags().StringVar(&role, "role", "developer", "developer or maintainer")
	return c
}

func newUserListCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "list [project]",
		Aliases: []string{"ls"},
		Short:   "List people, optionally only in one project",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			var l chaineev1.MemberList
			var opts []client.ListOption
			if len(args) == 1 {
				opts = append(opts, client.InNamespace(args[0]))
			}
			if err := pc.List(context.Background(), &l, opts...); err != nil {
				return err
			}
			var rows []tuple
			for _, m := range l.Items {
				rows = append(rows, tuple{
					"name": m.Name, "project": m.Namespace, "handle": m.Spec.Principal.Handle,
					"role": m.Spec.Role, "phase": phase(m.Status.Phase), "message": m.Status.Message,
				})
			}
			return printList(c, format, []string{"NAME", "PROJECT", "HANDLE", "ROLE", "PHASE", "MESSAGE"}, rows)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func newUserRemoveCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "remove <handle> <project>",
		Aliases: []string{"rm", "delete"},
		Short:   "Remove a person from a project (the forge membership is not revoked yet)",
		Args:    cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			member := &chaineev1.Member{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Member"},
				ObjectMeta: metav1.ObjectMeta{Name: strings.Split(args[0], "@")[0], Namespace: args[1]},
			}
			results, err := resource.Deleter{Client: pc}.DeleteObjects(context.Background(), member)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func phase(p chaineev1.Phase) string {
	if p == "" {
		return string(chaineev1.PhasePending)
	}
	return string(p)
}
