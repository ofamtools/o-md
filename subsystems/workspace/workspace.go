// Package workspace owns reusable composition and paired-location state.
package workspace

import "ofam.dev/ochazuke/ui"

type Workspace struct{}

func New() Workspace { return Workspace{} }
func (Workspace) Project(template ui.ViewNode, children []ui.ViewNode, ratio float64, horizontal bool) ui.ViewNode {
	return NewLayout(template, children, ratio, horizontal).View()
}
func Project(template ui.ViewNode, children []ui.ViewNode, ratio float64, horizontal bool) ui.ViewNode {
	return New().Project(template, children, ratio, horizontal)
}
