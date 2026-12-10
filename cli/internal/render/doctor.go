package render

import (
	"fmt"
	"io"
	"text/tabwriter"

	"chainee.org/chainee/cli/internal/doctor"
)

// Doctor renders the outcome of a diagnosis.
type Doctor struct {
	Format string
}

// Render implements the doctor output.
func (d Doctor) Render(w io.Writer, checks []doctor.Check) error {
	switch d.Format {
	case "json":
		return JSON{}.Render(w, checks)
	case "yaml":
		return YAML{}.Render(w, checks)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "STATUS\tCHECK\tDETAIL")
	for _, c := range checks {
		detail := c.Detail
		if c.Status == doctor.Fail && c.Fix != "" {
			detail = detail + "  → " + c.Fix
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", c.Status, c.Name, detail)
	}
	tw.Flush()
	ok, warn, fail, skipped := doctor.Summary(checks)
	fmt.Fprintf(w, "\n%d ok, %d warn, %d fail, %d skipped\n", ok, warn, fail, skipped)
	return nil
}
