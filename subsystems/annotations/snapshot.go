package annotations

import (
	"encoding/json"
	"fmt"
	"ofam.dev/o-md/subsystems/values"
	"sort"
)

// Snapshot binds dispatched note identities to their semantic content, not their
// source-order IDs. A later reorder cannot acknowledge a different note.
type Snapshot struct{ anchors []string }

func NewSnapshot(document values.Markdown, ids []string) (Snapshot, error) {
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	anchors := make([]string, 0, len(ids))
	for _, note := range document.Notes() {
		if wanted[note.ID()] {
			anchors = append(anchors, noteAnchor(note))
			delete(wanted, note.ID())
		}
	}
	if len(wanted) != 0 {
		return Snapshot{}, fmt.Errorf("selected notes changed before delivery")
	}
	return Snapshot{anchors: anchors}, nil
}
func noteAnchor(note values.Note) string {
	data, _ := json.Marshal([]string{note.Path(), note.Author(), note.Date(), note.Text()})
	return string(data)
}
func (s Snapshot) Mark(document values.Markdown) (string, error) {
	ids, err := s.locate(document)
	if err != nil {
		return "", err
	}
	elements := document.Elements()
	selected := make([]values.Element, 0, len(ids))
	for _, id := range ids {
		selected = append(selected, elements[NoteElement(document, id)])
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].Start() > selected[j].Start() })
	source := document.Source()
	for _, element := range selected {
		source, err = SetSent(source, element, true)
		if err != nil {
			return "", err
		}
	}
	return source, nil
}
func (s Snapshot) locate(document values.Markdown) ([]string, error) {
	candidates := map[string][]string{}
	for _, note := range document.Notes() {
		key := noteAnchor(note)
		candidates[key] = append(candidates[key], note.ID())
	}
	ids := make([]string, 0, len(s.anchors))
	for _, anchor := range s.anchors {
		matches := candidates[anchor]
		if len(matches) == 0 {
			return nil, fmt.Errorf("delivered note changed before markSent; local receipt retained for reconciliation")
		}
		ids = append(ids, matches[0])
		candidates[anchor] = matches[1:]
	}
	return ids, nil
}
