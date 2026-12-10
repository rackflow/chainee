package render

import (
	"fmt"
	"io"
	"text/tabwriter"

	"chainee.org/chainee/cli/internal/resource"
)

// Results renders the outcome of a write operation.
type Results struct {
	Format string
	Quiet  bool
}

// Render implements Renderer for write results.
func (r Results) Render(w io.Writer, results []resource.Result) error {
	switch r.Format {
	case "json":
		return JSON{}.Render(w, results)
	case "yaml":
		return YAML{}.Render(w, results)
	}
	if r.Quiet {
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "KIND\tNAME\tACTION")
	for _, res := range results {
		name := res.Name
		if res.Namespace != "" {
			name = res.Namespace + "/" + name
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", res.Kind, name, res.Action)
	}
	return tw.Flush()
}
