package catalog

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

type memoryFiles struct{ files map[string][]byte }

func (m *memoryFiles) Read(path string) ([]byte, error) {
	b, ok := m.files[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return b, nil
}
func (m *memoryFiles) Write(path string, b []byte) error {
	m.files[path] = append([]byte(nil), b...)
	return nil
}
func TestBuiltInAndUserCatalogSharePipeline(t *testing.T) {
	files := &memoryFiles{files: map[string][]byte{filepath.Join("config", "settings.json"): []byte(`{"clipboard":false,"owner.custom":true}`)}}
	c, err := New("config", files)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err = c.Load("settings", &settings); err != nil {
		t.Fatal(err)
	}
	if settings["clipboard"] != false || settings["owner.custom"] != true || settings["matchMode"] == nil {
		t.Fatalf("overlay lost default or custom settings: %v", settings)
	}
	if err = c.Apply("custom", []byte(`{"property":"value"}`)); err != nil {
		t.Fatal(err)
	}
	again, err := New("config", files)
	if err != nil {
		t.Fatal(err)
	}
	_ = again
	b, ok := c.Resolve("custom")
	if !ok || !json.Valid(b) {
		t.Fatal("custom catalog wasn't inspectable")
	}
	if err = c.Apply("custom", []byte(`broken`)); err == nil {
		t.Fatal("accepted malformed JSON")
	}
	if !errors.Is(isNotExist(), fs.ErrNotExist) {
		t.Fatal("unexpected fixture")
	}
}
func isNotExist() error { return fs.ErrNotExist }
