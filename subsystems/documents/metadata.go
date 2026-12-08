package documents

import (
	"encoding/json"
	"errors"
	"io/fs"
	"ofam.dev/o-md/subsystems/values"
	"path/filepath"
)

type engine struct {
	directory string
	files     *Files
}

func newEngine(directory string) *engine { return &engine{directory: directory, files: NewFiles()} }
func (e *engine) metadataPath() string   { return filepath.Join(e.directory, "documents.json") }
func (e *engine) snapshot() (*Snapshot, error) {
	b, err := e.files.Read(e.metadataPath())
	if errors.Is(err, fs.ErrNotExist) {
		return newSnapshot(), nil
	}
	if err != nil {
		return nil, err
	}
	s := newSnapshot()
	if err := s.decode(b); err != nil {
		return nil, err
	}
	return s, nil
}
func (e *engine) transact(fn func(*Snapshot) error) error { _, err := e.transactState(fn); return err }
func (e *engine) transactState(fn func(*Snapshot) error) (bool, error) {
	committed := false
	err := e.files.WithLock(filepath.Join(e.directory, "documents.lock"), func() error {
		s, err := e.snapshot()
		if err != nil {
			return err
		}
		if err = fn(s); err != nil {
			return err
		}
		b, err := s.bytes()
		if err != nil {
			return err
		}
		err = e.files.Write(e.metadataPath(), b)
		committed = err == nil || Published(err)
		return err
	})
	return committed, err
}
func (e *engine) open(ref string) (values.Record, error) {
	s, err := e.snapshot()
	if err != nil {
		return values.Record{}, err
	}
	return s.record(ref), nil
}

// Snapshot owns the persisted wire shape. Unknown metadata fields round-trip.
type Snapshot struct {
	raw       map[string]json.RawMessage
	docs      map[string]map[string]any
	relations []map[string]any
}

func newSnapshot() *Snapshot {
	return &Snapshot{raw: map[string]json.RawMessage{}, docs: map[string]map[string]any{}, relations: []map[string]any{}}
}
func (s *Snapshot) decode(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, &s.raw); err != nil {
		return err
	}
	if b := s.raw["docs"]; len(b) > 0 {
		if err := json.Unmarshal(b, &s.docs); err != nil {
			return err
		}
	}
	if b := s.raw["relations"]; len(b) > 0 {
		if err := json.Unmarshal(b, &s.relations); err != nil {
			return err
		}
	}
	if s.docs == nil {
		s.docs = map[string]map[string]any{}
	}
	return nil
}
func (s *Snapshot) bytes() ([]byte, error) {
	docs, err := json.Marshal(s.docs)
	if err != nil {
		return nil, err
	}
	rels, err := json.Marshal(s.relations)
	if err != nil {
		return nil, err
	}
	s.raw["docs"], s.raw["relations"] = docs, rels
	return json.MarshalIndent(s.raw, "", "  ")
}
func (s *Snapshot) record(ref string) values.Record {
	if d, ok := s.docs[ref]; ok {
		return s.documentRecord(ref, d)
	}
	for id, d := range s.docs {
		if d["path"] == ref {
			return s.documentRecord(id, d)
		}
	}
	return values.NewRecord("md.document", ref, map[string]any{"path": ref})
}
func (s *Snapshot) properties(d map[string]any) map[string]any {
	p := map[string]any{}
	if fields, ok := d["properties"].(map[string]any); ok {
		for k, v := range fields {
			p[k] = v
		}
	}
	p["path"] = d["path"]
	p["trashed"] = d["trashed"]
	return p
}
func (s *Snapshot) records() []values.Record {
	out := make([]values.Record, 0, len(s.docs))
	for id, d := range s.docs {
		out = append(out, s.documentRecord(id, d))
	}
	return out
}
func (e *engine) records() ([]values.Record, error) {
	s, err := e.snapshot()
	if err != nil {
		return nil, err
	}
	return s.records(), nil
}

func (s *Snapshot) documentRecord(id string, d map[string]any) values.Record {
	p := s.properties(d)
	kind := "md.document"
	if k, ok := p["kind"].(string); ok {
		kind = k
	}
	return values.NewRecord(kind, id, p)
}
