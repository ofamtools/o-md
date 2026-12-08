// Package rendering presents every Property/value through one form-backed ViewNode.
package rendering

import (
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

type Rendering struct{}

func New() Rendering { return Rendering{} }
func (Rendering) Project(title string, properties []core.ParamSpec, values map[string]any) ui.ViewNode {
	return NewPropertyPresentation(title, properties, values).View("properties")
}
func Project(title string, properties []core.ParamSpec, values map[string]any) ui.ViewNode {
	return New().Project(title, properties, values)
}
