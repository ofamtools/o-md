package workspace

import (
	"maps"
	"ofam.dev/ochazuke/ui"
)

type Layout struct {
	template   ui.ViewNode
	children   []ui.ViewNode
	ratio      float64
	horizontal bool
}

func NewLayout(template ui.ViewNode, children []ui.ViewNode, ratio float64, horizontal bool) Layout {
	return Layout{template: template, children: children, ratio: ratio, horizontal: horizontal}
}
func (l Layout) View() ui.ViewNode {
	n := l.template
	n.Children = l.children
	n.Ratio = l.ratio
	n.Props = maps.Clone(n.Props)
	if n.Props == nil {
		n.Props = map[string]any{}
	}
	n.Props["axis"] = "vertical"
	if l.horizontal {
		n.Props["axis"] = "horizontal"
	}
	return n
}

// LocationPair keeps both surfaces on one document without changing focus.
type LocationPair struct{ location, focus string }

func NewLocationPair(location, focus string) LocationPair {
	return LocationPair{location: location, focus: focus}
}
func (p LocationPair) Location() string             { return p.location }
func (p LocationPair) Focus() string                { return p.focus }
func (p *LocationPair) Reveal(location string)      { p.location = location }
func (p *LocationPair) FocusSurface(surface string) { p.focus = surface }
