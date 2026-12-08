package catalog

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
)

//go:embed data/*.json
var defaults embed.FS

// Storage is implemented by the documents subsystem's files capability.
type Storage interface {
	Read(string) ([]byte, error)
	Write(string, []byte) error
}
type engine struct {
	mu        sync.RWMutex
	documents map[string][]byte
	storage   Storage
	directory string
}

func New(directory string, storage Storage) (*Catalog, error) {
	e := &engine{documents: map[string][]byte{}, storage: storage, directory: directory}
	if err := e.load(); err != nil {
		return nil, err
	}
	return &Catalog{engine: e}, nil
}
func (e *engine) load() error {
	names, err := fs.Glob(defaults, "data/*.json")
	if err != nil {
		return err
	}
	for _, name := range names {
		b, err := defaults.ReadFile(name)
		if err != nil {
			return err
		}
		key := filepath.Base(name)
		if err = e.install(key, b); err != nil {
			return err
		}
		if err = e.overlay(key); err != nil {
			return err
		}
	}
	return nil
}
func (e *engine) overlay(name string) error {
	if e.storage == nil || e.directory == "" {
		return nil
	}
	b, err := e.storage.Read(filepath.Join(e.directory, name))
	if err != nil {
		if !fs.ValidPath(name) {
			return err
		}
		if isMissing(err) {
			return nil
		}
		return err
	}
	var existing, incoming map[string]any
	if json.Unmarshal(e.documents[name], &existing) == nil && json.Unmarshal(b, &incoming) == nil {
		for key, value := range incoming {
			existing[key] = value
		}
		merged, err := json.Marshal(existing)
		if err != nil {
			return err
		}
		b = merged
	}
	return e.install(name, b)
}
func (e *engine) install(name string, data []byte) error {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	e.documents[name] = append([]byte(nil), data...)
	return nil
}
func (e *engine) decode(name string, into any) error {
	b, ok := e.resolve(name)
	if !ok {
		return fmt.Errorf("unknown catalog %q", name)
	}
	return json.Unmarshal(b, into)
}
func (e *engine) resolve(name string) ([]byte, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	b, ok := e.documents[name+".json"]
	return append([]byte(nil), b...), ok
}
func (e *engine) apply(name string, data []byte) error {
	if !json.Valid(data) {
		return fmt.Errorf("%s: invalid JSON", name)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.storage != nil && e.directory != "" {
		if err := e.storage.Write(filepath.Join(e.directory, name+".json"), data); err != nil {
			return err
		}
	}
	return e.install(name+".json", data)
}
