package main

import (
	"encoding/json"
	"ofam.dev/o-md/subsystems/values"
)

func rowProperties(row docRow) map[string]any {
	return map[string]any{"id": row.ID, "kind": docKind, "title": row.Title, "path": row.Path, "root": row.Root, "folder": row.Folder, "modified": row.Modified, "archived": row.Archived, "open_tasks": row.OpenTasks, "open_notes": row.OpenNotes, "createdAt": row.Modified, "updatedAt": row.Modified}
}
func rowFromRecord(row docRow, r values.Record) docRow {
	b, _ := json.Marshal(r.Properties())
	_ = json.Unmarshal(b, &row)
	row.ID = r.ID()
	return row
}
func (s *Store) Properties(ref string) (map[string]any, error) {
	path, err := s.Resolve(ref)
	if err != nil {
		return nil, err
	}
	row, err := s.rawRow(s.rootOf(path), path)
	if err != nil {
		return nil, err
	}
	r, err := s.state.backend().Open(ref)
	if err != nil {
		return nil, err
	}
	p := defaultsForProperties(rowProperties(row))
	for k, v := range r.Properties() {
		if v != nil {
			p[k] = v
		}
	}
	p["id"] = r.ID()
	relations, err := s.Relations(func(x Relation) bool {
		return x.From == r.ID() || x.To == r.ID() || x.FormerFrom == r.ID() || x.FormerTo == r.ID() || x.From == path || x.To == path || x.FormerFrom == path || x.FormerTo == path
	})
	if err != nil {
		return nil, err
	}
	p["relations"] = relations
	return p, nil
}
func (s *Store) ApplyProperties(ref string, patch map[string]any) (docRow, error) {
	return s.ApplyPropertyChanges(ref, patch, nil)
}
func (s *Store) ApplyPropertyChanges(ref string, patch map[string]any, effects []values.Effect) (docRow, error) {
	path, err := s.Resolve(ref)
	if err != nil {
		return docRow{}, err
	}
	row, err := s.rawRow(s.rootOf(path), path)
	if err != nil {
		return docRow{}, err
	}
	r, err := s.state.backend().Apply(values.Change{Operation: "patch", Ref: path, Properties: patch, Effects: effects})
	if err != nil {
		return docRow{}, err
	}
	return rowFromRecord(row, r), nil
}
