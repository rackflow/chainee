// Package cmd holds the command tree of the chainee client.
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

type buildInfo struct {
	Version string
	Commit  string
	Date    string
}

var info buildInfo

// Execute runs the root command.
func Execute(version, commit, date string) error {
	info = buildInfo{Version: version, Commit: commit, Date: date}

	root := &cobra.Command{
		Use:   "chainee",
		Short: "Client for the chainee development platform",
		Long: `chainee is the client for a chainee platform.

It speaks only to the platform API: it reads and writes the platform objects and
renders what the operator reconciled. It never talks to the underlying services
(identity, forge, messaging) directly.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().String("kubeconfig", "", "path to kubeconfig")
	root.AddCommand(newVersionCmd(), newStatusCmd(),
		newUserCmd(), newRepoCmd(), newProjectCmd(), newTeamCmd(), newAgentCmd(),
		newApplyCmd(), newDeleteCmd(), newDoctorCmd())
	err := root.Execute()
	if _, ok := err.(errSilent); ok {
		os.Exit(1)
	}
	return err
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print client version information",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			fmt.Fprintf(c.OutOrStdout(), "chainee %s (commit %s, built %s)\n",
				info.Version, info.Commit, info.Date)
			return nil
		},
	}
}

// errDoctor reports a failed diagnosis without printing a second error line.
var errDoctor = errSilent{}

type errSilent struct{}

func (errSilent) Error() string { return "" }
