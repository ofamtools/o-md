package documents

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"ofam.dev/o-md/subsystems/values"
)

func freshID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "md-" + hex.EncodeToString(b[:]), nil
}
func (s *Snapshot) adopt(ref string) (string, error) {
	r := s.record(ref)
	if _, ok := s.docs[r.ID()]; ok {
		return r.ID(), nil
	}
	id, err := freshID()
	if err != nil {
		return "", err
	}
	s.docs[id] = map[string]any{"path": ref}
	s.rekeyRelations(ref, id)
	return id, nil
}
func (s *Snapshot) rekeyRelations(from, to string) {
	for _, r := range s.relations {
		rewriteRelation(r, []string{from}, to)
	}
}
func (s *Snapshot) patch(ref string, patch map[string]any) (values.Record, error) {
	id, err := s.adopt(ref)
	if err != nil {
		return values.Record{}, err
	}
	d := s.docs[id]
	props := s.properties(d)
	for k, v := range patch {
		props[k] = v
	}
	nextID, err := s.identity(id, props)
	if err != nil {
		return values.Record{}, err
	}
	if relations, ok := patch["relations"]; ok {
		path, _ := d["path"].(string)
		normalized, err := s.assignRelations(nextID, relations, []string{ref, id, path})
		if err != nil {
			return values.Record{}, err
		}
		props["relations"] = normalized
	}
	d["properties"] = props
	d["path"] = props["path"]
	d["trashed"] = props["trashed"]
	s.docs[nextID] = d
	return s.record(nextID), nil
}
func (s *Snapshot) move(from, to string) (values.Record, error) {
	for _, d := range s.docs {
		if d["path"] == to && d["trashed"] != true {
			return values.Record{}, fmt.Errorf("%s already belongs to another document", to)
		}
	}
	return s.patch(from, map[string]any{"path": to})
}
func (e *engine) apply(c values.Change) (values.Record, error) {
	var out values.Record
	effects := NewEffects(c.Effects)
	committed, err := e.transactState(func(s *Snapshot) error {
		var err error
		out, err = s.apply(c)
		if err != nil {
			return err
		}
		return effects.Apply()
	})
	if err != nil && !committed {
		err = joinRollback(err, effects.Rollback())
	}
	if err != nil && !committed && c.Rollback != nil {
		return out, joinRollback(err, c.Rollback())
	}
	return out, err
}
func (s *Snapshot) apply(c values.Change) (values.Record, error) {
	switch c.Operation {
	case "patch", "adopt":
		return s.patch(c.Ref, c.Properties)
	case "move":
		return s.move(c.Ref, c.Destination)
	case "trash":
		return s.patch(c.Ref, map[string]any{"trashed": true})
	case "restore":
		return s.patch(c.Ref, map[string]any{"trashed": false})
	default:
		return values.Record{}, fmt.Errorf("unknown document transition %q", c.Operation)
	}
}

func (s *Snapshot) identity(id string, props map[string]any) (string, error) {
	nextID := id
	if v, ok := props["id"].(string); ok {
		nextID = v
	}
	if nextID == id {
		return id, nil
	}
	if _, exists := s.docs[nextID]; exists {
		return "", fmt.Errorf("document identity %q already exists", nextID)
	}
	delete(s.docs, id)
	s.rekeyRelations(id, nextID)
	return nextID, nil
}
