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

func newRepoCmd() *cobra.Command {
	return noun("repo", []string{"repos", "repository", "repositories"},
		"Manage the repositories of a project",
		newRepoAddCmd(), newRepoListCmd(), newRepoRemoveCmd())
}

func newRepoAddCmd() *cobra.Command {
	var format, mode, url, name2, credentials string
	c := &cobra.Command{
		Use:     "add <source|name> <project>",
		Aliases: []string{"create"},
		Short:   "Add a repository to a project, importing it when a source is given",
		Long: `Add a repository to a project.

The first argument is either a clone URL, from which the name is derived and the
history imported, or a plain name, which creates an empty repository.

  chainee repo add https://github.com/owner/project demo
  chainee repo add api demo
  chainee repo add api demo --url https://github.com/owner/project.git`,
		Args:    cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			// the first argument may be the source itself: derive the name from it
			name := args[0]
			if looksLikeSource(name) {
				if url == "" {
					url = name
				}
				name = nameFromSource(name)
			}
			if name2 != "" {
				name = name2
			}
			if name == "" {
				return fmt.Errorf("cannot derive a repository name from %q: pass a name explicitly", args[0])
			}
			repo := &chaineev1.Repository{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Repository"},
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: args[1],
					Annotations: sourceAnnotation(url)},
				Spec: chaineev1.RepositorySpec{Mode: mode, URL: url, CredentialsRef: credentials},
			}
			results, err := resource.Applier{Client: pc}.ApplyObjects(context.Background(), repo)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	c.Flags().StringVar(&mode, "mode", "work", "work or reference")
	c.Flags().StringVar(&url, "url", "", "source clone URL to import; empty creates an empty repository")
	c.Flags().StringVar(&name2, "name", "", "repository name when the source does not provide one")
	c.Flags().StringVar(&credentials, "credentials", "", "secret holding username and password for a private source")
	return c
}

func newRepoListCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "list [project]",
		Aliases: []string{"ls"},
		Short:   "List repositories, optionally only in one project",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			var l chaineev1.RepositoryList
			var opts []client.ListOption
			if len(args) == 1 {
				opts = append(opts, client.InNamespace(args[0]))
			}
			if err := pc.List(context.Background(), &l, opts...); err != nil {
				return err
			}
			var rows []tuple
			for _, r := range l.Items {
				rows = append(rows, tuple{
					"name": r.Name, "project": r.Namespace, "mode": r.Spec.Mode,
					"fullname": r.Status.FullName, "phase": phase(r.Status.Phase),
					"source": r.Spec.URL,
				})
			}
			return printList(c, format, []string{"NAME", "PROJECT", "MODE", "FULLNAME", "SOURCE", "PHASE"}, rows)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func newRepoRemoveCmd() *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:     "remove <name> <project>",
		Aliases: []string{"rm", "delete"},
		Short:   "Remove a repository binding from a project (the forge repository is kept)",
		Args:    cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			pc, err := clientFrom(c)
			if err != nil {
				return err
			}
			repo := &chaineev1.Repository{
				TypeMeta:   metav1.TypeMeta{APIVersion: chaineev1.GroupVersion.String(), Kind: "Repository"},
				ObjectMeta: metav1.ObjectMeta{Name: args[0], Namespace: args[1]},
			}
			results, err := resource.Deleter{Client: pc}.DeleteObjects(context.Background(), repo)
			if err != nil {
				return err
			}
			return emit(c, format, false, results)
		},
	}
	c.Flags().StringVarP(&format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

// sourceAnnotation keeps the origin of an imported repository.
func sourceAnnotation(source string) map[string]string {
	if source == "" {
		return nil
	}
	return map[string]string{"chainee.org/source": source}
}

// looksLikeSource reports whether an argument is a clone URL rather than a name.
func looksLikeSource(s string) bool {
	return strings.Contains(s, "://") || (strings.Contains(s, "@") && strings.Contains(s, ":"))
}

// nameFromSource derives a repository name from a clone URL.
func nameFromSource(s string) string {
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	return s
}
