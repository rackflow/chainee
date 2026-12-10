package render

import (
	"io"

	"sigs.k8s.io/yaml"

)

// YAML renders the report as YAML.
type YAML struct{}

// Name implements Renderer.
func (YAML) Name() string { return "yaml" }

// Render implements Renderer.
func (YAML) Render(w io.Writer, v any) error {
	b, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}
