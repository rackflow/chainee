package cmd

import (
	"context"

	"github.com/spf13/cobra"

	"chainee.org/chainee/cli/internal/doctor"
	"chainee.org/chainee/cli/internal/platform"
	"chainee.org/chainee/cli/internal/render"
)

type doctorOptions struct {
	format string
}

func newDoctorCmd() *cobra.Command {
	o := &doctorOptions{}
	c := &cobra.Command{
		Use:   "doctor",
		Short: "Check that the platform is reachable and coherent",
		Long: `Check the platform from the client's point of view.

Verifies cluster access, the API kinds, the operator, every provider, the
templates and the projects. Each failure names the fix.`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runDoctor(c, o)
		},
	}
	c.Flags().StringVarP(&o.format, "format", "o", "table", "output format: table, json or yaml")
	return c
}

func runDoctor(c *cobra.Command, o *doctorOptions) error {
	var pc *platform.Client
	if client, err := clientFrom(c); err == nil {
		pc = client
	}
	checks := doctor.Runner{Client: pc}.Run(context.Background())
	if err := (render.Doctor{Format: o.format}).Render(c.OutOrStdout(), checks); err != nil {
		return err
	}
	if doctor.Failing(checks) {
		return errDoctor
	}
	return nil
}
