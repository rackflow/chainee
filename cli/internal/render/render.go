// Package render turns a status report into bytes.
//
// A Renderer is an output port: the collector produces data, each renderer
// decides how it is presented. Adding a format means adding a file here, never
// touching the command or the collector.
package render

import (
	"fmt"
	"io"

)

// Renderer writes a report in one format.
type Renderer interface {
	// Name is the value accepted by --format.
	Name() string
	// Render writes any report value in this format.
	Render(w io.Writer, v any) error
}

// Formats lists the available renderers.
func Formats() []Renderer {
	return []Renderer{Table{}, JSON{}, YAML{}}
}

// ByName returns the renderer for a format, or an error naming the options.
func ByName(name string) (Renderer, error) {
	for _, r := range Formats() {
		if r.Name() == name {
			return r, nil
		}
	}
	return nil, fmt.Errorf("unknown format %q: use table, json or yaml", name)
}
