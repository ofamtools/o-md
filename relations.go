package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

// documentState keeps document identities and relations as metadata
// (documents.json under the data directory), never as edits to the
// Markdown. Transactions reload under an advisory lock. The file format is
// unchanged from o-md v0.2 (ochazuke v1), so existing data keeps working.
type documentState struct {
	dir     func() string
	mu      sync.Mutex
	replace func(string, string) error
}

type documentRecords struct {
	Docs      map[string]documentRecord `json:"docs"`
	changed   bool
	rollback  func() error
	Relations []Relation `json:"relations"`
}

type documentRecord struct {
	Path    string `json:"path"`
	Trashed bool   `json:"trashed,omitempty"`
}

// Relation is one stored relation row, in ochazuke v1's wire shape so
// documents.json round-trips unchanged.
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

func (s *documentState) transaction(write bool, fn func(*documentRecords) error) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "documents.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	state := documentRecords{}
	defer func() {
		if err != nil && state.rollback != nil {
			err = errors.Join(err, state.rollback())
		}
	}()
	path := filepath.Join(dir, "documents.json")
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &state); err != nil {
			return err
		}
	}
	if state.Docs == nil {
		state.Docs = map[string]documentRecord{}
	}
	if err := fn(&state); err != nil {
		return err
	}
	if !write || !state.changed {
		return nil
	}
	b, err = json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".documents-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if s.replace != nil {
		return s.replace(tmp.Name(), path)
	}
	return os.Rename(tmp.Name(), path)
}

func (s *documentState) identify(rows []docRow) error {
	if len(rows) == 0 {
		return nil
	}
	return s.transaction(true, func(state *documentRecords) error { return state.identify(rows) })
}

func (state *documentRecords) identify(rows []docRow) error {
	byPath := make(map[string]string, len(state.Docs))
	for id, doc := range state.Docs {
		if !doc.Trashed {
			byPath[doc.Path] = id
		}
	}
	for i := range rows {
		id := byPath[rows[i].Path]
		if id == "" {
			var buf [16]byte
			if _, err := rand.Read(buf[:]); err != nil {
				return err
			}
			id = "md-" + hex.EncodeToString(buf[:])
			state.Docs[id] = documentRecord{Path: rows[i].Path}
			state.changed = true
			byPath[rows[i].Path] = id
		}
		rows[i].ID = id
	}
	return nil
}

func (s *documentState) path(id string) (string, error) {
	var path string
	err := s.transaction(false, func(state *documentRecords) error {
		doc, ok := state.Docs[id]
		if ok && doc.Trashed {
			return fmt.Errorf("document %s is in the system trash", id)
		}
		path = doc.Path
		return nil
	})
	if err != nil {
		return "", err
	}
	if path != "" {
		return path, nil
	}
	if len(id) == 35 && id[:3] == "md-" {
		return "", fmt.Errorf("unknown document %s", id)
	}
	return expand(id)
}

func (s *documentState) move(from, to string) error {
	return s.transaction(true, func(state *documentRecords) error {
		for _, doc := range state.Docs {
			if doc.Path == to && !doc.Trashed {
				return fmt.Errorf("%s already belongs to another document", to)
			}
		}
		if err := moveDocument(from, to); err != nil {
			return err
		}
		state.rollback = func() error { return moveDocument(to, from) }
		for id, doc := range state.Docs {
			if doc.Path == from && !doc.Trashed {
				doc.Path = to
				state.Docs[id] = doc
				state.changed = true
			}
		}
		if !state.changed {
			return state.identify([]docRow{{Path: to}})
		}
		return nil
	})
}

// Relations lists the stored relations match keeps, by position.
func (s *documentState) Relations(match func(Relation) bool) ([]Relation, error) {
	out := []Relation{}
	err := s.transaction(false, func(state *documentRecords) error {
		for _, x := range state.Relations {
			if match == nil || match(x) {
				out = append(out, x)
			}
		}
		return nil
	})
	slices.SortStableFunc(out, func(a, b Relation) int { return a.Position - b.Position })
	return out, err
}

// Put stores x, replacing the relation with the same ID.
func (s *documentState) Put(x Relation) error {
	return s.transaction(true, func(state *documentRecords) error {
		i := slices.IndexFunc(state.Relations, func(old Relation) bool { return old.ID() == x.ID() })
		if i < 0 {
			state.Relations = append(state.Relations, x)
		} else {
			state.Relations[i] = x
		}
		state.changed = true
		return nil
	})
}

// Remove deletes the relation with x's ID.
func (s *documentState) Remove(x Relation) error {
	return s.transaction(true, func(state *documentRecords) error {
		state.Relations = slices.DeleteFunc(state.Relations, func(old Relation) bool { return old.ID() == x.ID() })
		state.changed = true
		return nil
	})
}

func (s *documentState) markTrashed(path string) error {
	return s.transaction(true, func(state *documentRecords) error {
		for id, doc := range state.Docs {
			if doc.Path == path && !doc.Trashed {
				doc.Trashed = true
				state.Docs[id] = doc
				state.changed = true
			}
		}
		return nil
	})
}

// trashedDoc is one document o-md moved to the system trash.
type trashedDoc struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

func (s *documentState) trashed() ([]trashedDoc, error) {
	out := []trashedDoc{}
	err := s.transaction(false, func(state *documentRecords) error {
		for id, doc := range state.Docs {
			if doc.Trashed {
				out = append(out, trashedDoc{ID: id, Path: doc.Path})
			}
		}
		return nil
	})
	slices.SortFunc(out, func(a, b trashedDoc) int { return strings.Compare(a.Path, b.Path) })
	return out, err
}

// restore brings trashed document id back to its path: from the file
// found (a file in the system trash, moved back) or else written with
// text. It never overwrites a file.
func (s *documentState) restore(id, text string, found func(string) string) (string, error) {
	var path string
	err := s.transaction(true, func(state *documentRecords) error {
		doc, ok := state.Docs[id]
		if !ok || !doc.Trashed {
			return fmt.Errorf("document %s is not in the system trash", id)
		}
		path = doc.Path
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if src := found(path); src != "" {
			if err := moveDocument(src, path); err != nil {
				return err
			}
			state.rollback = func() error { return moveDocument(path, src) }
		} else {
			if err := writeNewDocument(path, text); err != nil {
				return err
			}
			state.rollback = func() error { return os.Remove(path) }
		}
		doc.Trashed = false
		state.Docs[id] = doc
		state.changed = true
		return nil
	})
	return path, err
}
