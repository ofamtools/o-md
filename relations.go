package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"ofam.dev/o-md/subsystems/documents"
	"ofam.dev/o-md/subsystems/values"
	"path/filepath"
	"strings"
)

type documentState struct{ dir func() string }

func (s *documentState) backend() *documents.Documents { return documents.New(s.dir()) }

type Relation struct {
	Kind       string         `json:"kind"`
	From       string         `json:"from,omitempty"`
	To         string         `json:"to,omitempty"`
	Text       string         `json:"text,omitempty"`
	Data       map[string]any `json:"data,omitempty"`
	Position   int            `json:"position,omitempty"`
	Archived   bool           `json:"archived,omitempty"`
	FormerFrom string         `json:"formerFrom,omitempty"`
	FormerTo   string         `json:"formerTo,omitempty"`
}

// ID is the relation's identity: its kind and ends.
func (x Relation) ID() string {
	return strings.Join([]string{x.Kind, x.From, x.To, x.FormerFrom, x.FormerTo}, "\x00")
}

func (s *documentState) identify(rows []docRow) error {
	for i := range rows {
		r, err := s.backend().Apply(values.Change{Operation: "adopt", Ref: rows[i].Path})
		if err != nil {
			return err
		}
		rows[i].ID = r.ID()
	}
	return nil
}
func (s *documentState) observe(rows []docRow) error {
	for i := range rows {
		r, err := s.backend().Open(rows[i].Path)
		if err != nil {
			return err
		}
		rows[i] = rowFromRecord(rows[i], r)
	}
	return nil
}
func (s *documentState) path(ref string) (string, error) {
	r, err := s.backend().Open(ref)
	if err != nil {
		return "", err
	}
	if r.Value("trashed") == true {
		return "", fmt.Errorf("document %s is in the system trash", ref)
	}
	p, _ := r.Value("path").(string)
	if p == ref && strings.HasPrefix(ref, "md-") {
		return "", fmt.Errorf("unknown document %s", ref)
	}
	return expand(p)
}
func (s *documentState) move(from, to string) error {
	if err := moveDocument(from, to); err != nil {
		if documents.Published(err) {
			return errors.Join(err, moveDocument(to, from))
		}
		return err
	}
	_, err := s.backend().Apply(values.Change{Operation: "move", Ref: from, Destination: to, Rollback: func() error { return moveDocument(to, from) }})
	return err
}
func relationMap(r Relation) map[string]any {
	b, _ := json.Marshal(r)
	var p map[string]any
	_ = json.Unmarshal(b, &p)
	return p
}
func (s *documentState) Relations(match func(Relation) bool) ([]Relation, error) {
	list, err := documents.NewRelations(s.dir()).List()
	if err != nil {
		return nil, err
	}
	out := []Relation{}
	for _, p := range list {
		b, _ := json.Marshal(p)
		var r Relation
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		if match == nil || match(r) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (s *documentState) Put(r Relation) error {
	return documents.NewRelations(s.dir()).Put(relationMap(r))
}
func (s *documentState) Remove(r Relation) error {
	return documents.NewRelations(s.dir()).Remove(r.ID())
}
func (s *documentState) markTrashed(path string) error {
	_, err := s.backend().Apply(values.Change{Operation: "trash", Ref: path})
	return err
}

type trashedDoc struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

func (s *documentState) trashed() ([]trashedDoc, error) {
	page, err := s.backend().Query(values.Query{}, nil)
	if err != nil {
		return nil, err
	}
	out := []trashedDoc{}
	for _, r := range page.Records() {
		if r.Value("trashed") == true {
			p, _ := r.Value("path").(string)
			out = append(out, trashedDoc{r.ID(), p})
		}
	}
	return out, nil
}
func (s *documentState) restore(id, text string, found func(string) string) (string, error) {
	r, err := s.backend().Open(id)
	if err != nil {
		return "", err
	}
	if r.Value("trashed") != true {
		return "", fmt.Errorf("document %s is not in the system trash", id)
	}
	path, _ := r.Value("path").(string)
	files := documents.NewFiles()
	if err = files.Mkdir(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	var rollback func() error
	if src := found(path); src != "" {
		err = files.Move(src, path)
		rollback = func() error { return files.Move(path, src) }
	} else {
		err = files.New(path, []byte(text))
		rollback = func() error { return files.Remove(path) }
	}
	if err != nil {
		return "", err
	}
	_, err = s.backend().Apply(values.Change{Operation: "restore", Ref: id})
	if err != nil && !documents.Published(err) {
		return "", errors.Join(err, rollback())
	}
	return path, nil
}
func (s *Store) Relations(match func(Relation) bool) ([]Relation, error) {
	return s.state.Relations(match)
}
func (s *Store) PutRelation(r Relation) error    { return s.state.Put(r) }
func (s *Store) RemoveRelation(r Relation) error { return s.state.Remove(r) }
func (s *Store) EditRelation(oldID string, next Relation) error {
	return documents.NewRelations(s.dataDir()).Edit(oldID, relationMap(next))
}
