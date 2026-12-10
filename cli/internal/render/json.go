package render

import (
	"encoding/json"
	"io"

)

// JSON renders the report as JSON.
type JSON struct{}

// Name implements Renderer.
func (JSON) Name() string { return "json" }

// Render implements Renderer.
func (JSON) Render(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
