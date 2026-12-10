package render

import (
	"fmt"
	"io"
	"text/tabwriter"

	"chainee.org/chainee/cli/internal/status"
)

// Table renders a human-readable table.
type Table struct{}

// Name implements Renderer.
func (Table) Name() string { return "table" }

// Render implements Renderer.
func (Table) Render(w io.Writer, v any) error {
	r, ok := v.(*status.Report)
	if !ok {
		return fmt.Errorf("table renderer got %T", v)
	}
	if len(r.Projects) == 0 {
		_, err := fmt.Fprintln(w, "no projects found")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "KIND\tNAME\tPHASE\tACTION")
	for _, p := range r.Projects {
		row(tw, "Project", p.Name, p.Phase, p.Action)
		for _, m := range p.Members {
			row(tw, "  Member", m.Name, m.Phase, m.Action)
		}
		for _, repo := range p.Repositories {
			// a failed repository has nothing useful to say but its reason
			detail := repo.FullName
			if detail == "" || repo.Message != "" {
				detail = repo.Message
			}
			if detail == "" {
				detail = repo.Mode
			}
			row(tw, "  Repository", repo.Name, repo.Phase, detail)
		}
		for _, rm := range p.Rooms {
			detail := rm.Alias
			if len(rm.Invited) > 0 {
				detail = detailf_("%s  (%d invited)", rm.Alias, len(rm.Invited))
			}
			row(tw, "  Room", rm.Name, rm.Phase, detail)
		}
		for _, a := range p.Agents {
			detail := ""
			if a.Revision != "" {
				detail = "rev " + a.Revision
			} else if a.SpecHash != "" {
				detail = "spec " + a.SpecHash
			}
			if a.Phase != "Ready" {
				detail = a.Message
			}
			row(tw, "  Agent", a.Name, a.Phase, detail)
		}
	}
	return tw.Flush()
}

func detailf_(format string, args ...any) string { return fmt.Sprintf(format, args...) }

func row(w *tabwriter.Writer, kind, name, phase, action string) {
	fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", kind, name, phase, action)
}
