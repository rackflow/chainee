package cmd

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"chainee.org/chainee/cli/internal/platform"
	"chainee.org/chainee/cli/internal/render"
	"chainee.org/chainee/cli/internal/resource"
)

// clientFrom builds a platform client from the persistent --kubeconfig flag.
func clientFrom(c *cobra.Command) (*platform.Client, error) {
	path, err := c.Flags().GetString("kubeconfig")
	if err != nil {
		return nil, err
	}
	return platform.New(path)
}

// emit renders write results with the requested format.
func emit(c *cobra.Command, format string, quiet bool, results []resource.Result) error {
	return render.Results{Format: format, Quiet: quiet}.Render(c.OutOrStdout(), results)
}

// tuple is one row of a listing.
type tuple map[string]string

// printList renders a listing as a table, or as json/yaml for machines.
func printList(c *cobra.Command, format string, headers []string, rows []tuple) error {
	if format == "json" || format == "yaml" {
		if rows == nil {
			rows = []tuple{}
		}
		r, err := render.ByName(format)
		if err != nil {
			return err
		}
		return r.Render(c.OutOrStdout(), rows)
	}
	w := tabwriter.NewWriter(c.OutOrStdout(), 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	for _, r := range rows {
		cells := make([]string, len(headers))
		for i, h := range headers {
			cells[i] = r[strings.ToLower(h)]
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	return w.Flush()
}


// noun builds a command grouping verbs for one kind, with synonyms so both the
// plain word and the platform's internal kind are accepted.
func noun(use string, aliases []string, short string, verbs ...*cobra.Command) *cobra.Command {
	c := &cobra.Command{Use: use, Aliases: aliases, Short: short}
	c.AddCommand(verbs...)
	return c
}
