package documents

import (
	"encoding/json"
	"slices"
	"strings"
)

// Relations owns the metadata relation collection, exposed through one API.
type Relations struct{ engine *engine }

func NewRelations(directory string) *Relations { return &Relations{engine: newEngine(directory)} }
func relationID(row map[string]any) string {
	parts := make([]string, 0, 5)
	for _, k := range []string{"kind", "from", "to", "formerFrom", "formerTo"} {
		v, _ := row[k].(string)
		parts = append(parts, v)
	}
	return strings.Join(parts, "\x00")
}
func copyRelation(row map[string]any) map[string]any {
	b, _ := json.Marshal(row)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}
func (s *Snapshot) listRelations() []map[string]any {
	out := make([]map[string]any, 0, len(s.relations))
	for _, r := range s.relations {
		out = append(out, copyRelation(r))
	}
	slices.SortStableFunc(out, func(a, b map[string]any) int { return relationPosition(a) - relationPosition(b) })
	return out
}
func relationPosition(r map[string]any) int {
	switch v := r["position"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}
func (r *Relations) List() ([]map[string]any, error) {
	s, err := r.engine.snapshot()
	if err != nil {
		return nil, err
	}
	return s.listRelations(), nil
}
func (s *Snapshot) putRelation(oldID string, row map[string]any) {
	id := relationID(row)
	s.relations = slices.DeleteFunc(s.relations, func(r map[string]any) bool { k := relationID(r); return k == oldID || k == id })
	s.relations = append(s.relations, copyRelation(row))
}
func (r *Relations) Put(row map[string]any) error { return r.Edit(relationID(row), row) }
func (r *Relations) Edit(oldID string, row map[string]any) error {
	return r.engine.transact(func(s *Snapshot) error { s.putRelation(oldID, row); return nil })
}
func (s *Snapshot) removeRelation(id string) {
	s.relations = slices.DeleteFunc(s.relations, func(row map[string]any) bool { return relationID(row) == id })
}
func (r *Relations) Remove(id string) error {
	return r.engine.transact(func(s *Snapshot) error { s.removeRelation(id); return nil })
}

func (s *Snapshot) assignRelations(id string, value any, aliases []string) ([]map[string]any, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err = json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	identities := append([]string{id}, aliases...)
	s.relations = slices.DeleteFunc(s.relations, func(r map[string]any) bool { return relationNamesAny(r, identities) })
	for _, row := range rows {
		rewriteRelation(row, aliases, id)
		s.putRelation(relationID(row), row)
	}
	return rows, nil
}
func relationNamesAny(row map[string]any, ids []string) bool {
	for _, k := range []string{"from", "to", "formerFrom", "formerTo"} {
		v, _ := row[k].(string)
		if v != "" && slices.Contains(ids, v) {
			return true
		}
	}
	return false
}
func rewriteRelation(row map[string]any, aliases []string, id string) {
	for _, k := range []string{"from", "to", "formerFrom", "formerTo"} {
		old, _ := row[k].(string)
		if old != "" && slices.Contains(aliases, old) {
			row[k] = id
		}
	}
}
