package annotations

import (
	"fmt"
	"ofam.dev/o-md/subsystems/values"
	"strings"
)

type NoteThread struct{ document values.Markdown }

func NewNoteThread(document values.Markdown) *NoteThread { return &NoteThread{document: document} }
func (n *NoteThread) Inspect() values.Markdown           { return n.document }
func (n *NoteThread) Apply(change values.Annotation) (values.AnnotationEdit, error) {
	operations := map[string]func(values.Annotation) (values.AnnotationEdit, error){
		"add": n.add, "reply": n.reply, "resolve": n.resolve, "unresolve": n.reopen, "delete": n.remove, "edit": n.edit,
	}
	op, ok := operations[change.Operation]
	if !ok {
		return values.AnnotationEdit{}, fmt.Errorf("unknown annotation operation %q", change.Operation)
	}
	return op(change)
}
func (n *NoteThread) add(change values.Annotation) (values.AnnotationEdit, error) {
	at, err := NewChecklist(n.document).Find(change.Item)
	if err != nil {
		return values.AnnotationEdit{}, err
	}
	next, offset, err := AddNote(n.document, at, change.Author, change.Date, change.Text)
	return values.NewAnnotationEdit(next, offset), err
}
func (n *NoteThread) reply(change values.Annotation) (values.AnnotationEdit, error) {
	at := NoteElement(n.document, change.ID)
	next, offset, err := ReplyNote(n.document, at, change.Author, change.Date, change.Text)
	return values.NewAnnotationEdit(next, offset), err
}
func (n *NoteThread) resolve(change values.Annotation) (values.AnnotationEdit, error) {
	return n.flags(change.ID, true)
}
func (n *NoteThread) reopen(change values.Annotation) (values.AnnotationEdit, error) {
	return n.flags(change.ID, false)
}
func (n *NoteThread) flags(id string, resolved bool) (values.AnnotationEdit, error) {
	element, err := n.element(id)
	if err != nil {
		return values.AnnotationEdit{}, err
	}
	next, err := SetResolved(n.document.Source(), element, resolved)
	return values.NewAnnotationEdit(next, 0), err
}
func (n *NoteThread) element(id string) (values.Element, error) {
	at := NoteElement(n.document, id)
	if at < 0 {
		return values.Element{}, fmt.Errorf("no note %s", id)
	}
	return n.Inspect().Elements()[at], nil
}
func (n *NoteThread) remove(change values.Annotation) (values.AnnotationEdit, error) {
	element, err := n.element(change.ID)
	if err != nil {
		return values.AnnotationEdit{}, err
	}
	start, end := element.Start(), element.End()
	if end < len(n.document.Source()) {
		end++
	} else if start > 0 {
		start--
	}
	return values.NewAnnotationEdit(n.document.Source()[:start]+n.document.Source()[end:], 0), nil
}
func (n *NoteThread) edit(change values.Annotation) (values.AnnotationEdit, error) {
	element, err := n.element(change.ID)
	if err != nil {
		return values.AnnotationEdit{}, err
	}
	source, err := SetSent(n.document.Source(), element, false)
	if err != nil {
		return values.AnnotationEdit{}, err
	}
	clean, err := CleanNote(change.Text)
	if err != nil {
		return values.AnnotationEdit{}, err
	}
	end := element.End() + len(source) - len(n.document.Source())
	first, _, _ := strings.Cut(source[element.Start():end], "\n")
	headEnd := noteTextStart(first)
	lines := strings.Split(clean, "\n")
	out := first[:headEnd] + lines[0]
	for _, line := range lines[1:] {
		out += "\n" + strings.Repeat(" ", element.Indent()) + strings.TrimRight("> "+line, " ")
	}
	return values.NewAnnotationEdit(source[:element.Start()]+out+source[end:], 0), nil
}
func noteTextStart(first string) int {
	start := strings.IndexByte(first, '>') + 1
	if start < len(first) && first[start] == ' ' {
		start++
	}
	if match := noteAuthor.FindStringIndex(first[start:]); match != nil {
		return start + match[1]
	}
	return start
}
