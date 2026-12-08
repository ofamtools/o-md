package rendering

import (
	"ofam.dev/ochazuke/ui"
	"slices"
)

// Modal is the single composable ViewNode container for every overlay.
type Modal struct {
	template ui.ViewNode
	children []ui.ViewNode
}

func NewModal(template ui.ViewNode, children []ui.ViewNode) Modal {
	return Modal{template: template, children: slices.Clone(children)}
}
func (m Modal) View() ui.ViewNode {
	node := m.template
	node.Children = slices.Clone(m.children)
	if node.Title == "" && len(m.children) > 0 {
		node.Title = m.children[0].Title
	}
	return node
}
