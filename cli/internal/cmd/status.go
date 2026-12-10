package cmd

import (
	"context"

	"github.com/spf13/cobra"

	"chainee.org/chainee/cli/internal/platform"
	"chainee.org/chainee/cli/internal/render"
	"chainee.org/chainee/cli/internal/status"
)

type statusOptions struct {
	kubeconfig string
	namespace  string
	format     string
}

func newStatusCmd() *cobra.Command {
	o := &statusOptions{}
	c := &cobra.Command{
		Use:   "status [project]",
		Short: "Show projects, their members, repositories and agents",
		Long: `Show what the platform has reconciled, and what a human must do next.

Each entry that is not Ready carries the action required, with a link where the
action happens in another system. Formats: table (default), json, yaml.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 1 {
				o.namespace = args[0]
			}
			return runStatus(c, o)
		},
	}
	c.Flags().StringVar(&o.kubeconfig, "kubeconfig", "", "path to kubeconfig")
	c.Flags().StringVarP(&o.namespace, "namespace", "n", "", "project namespace (default: all)")
	c.Flags().StringVarP(&o.format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

// runStatusFor reuses the status collector for one project.
func runStatusFor(c *cobra.Command, project, format string) error {
	return runStatus(c, &statusOptions{namespace: project, format: format,
		kubeconfig: flagString(c, "kubeconfig")})
}

func flagString(c *cobra.Command, name string) string {
	v, err := c.Flags().GetString(name)
	if err != nil {
		return ""
	}
	return v
}

func runStatus(c *cobra.Command, o *statusOptions) error {
	renderer, err := render.ByName(o.format)
	if err != nil {
		return err
	}
	pc, err := platform.New(o.kubeconfig)
	if err != nil {
		return err
	}
	report, err := status.Collector{Client: pc, Namespace: o.namespace}.
		Collect(context.Background())
	if err != nil {
		return err
	}
	return renderer.Render(c.OutOrStdout(), report)
}
