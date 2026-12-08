package documents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"ofam.dev/o-md/subsystems/values"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestQueryIsObservationalAndUncapped(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "metadata")
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2005; i++ {
		if err := os.WriteFile(filepath.Join(docs, fmt.Sprintf("%04d.md", i)), []byte("# Title\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d := New(data)
	p := values.NewPagination(2000, 10)
	page, err := d.Query(values.Query{Roots: []string{docs}}, &p)
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalItems() != 2005 || page.ItemCount() != 5 || !page.Coverage().Complete() || !page.HasPrev() {
		t.Fatalf("wrong coverage: %+v", page)
	}
	if _, err := os.Stat(data); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("query created metadata: %v", err)
	}
}
func TestPropertyEditsAndRelationRekeyPersist(t *testing.T) {
	data := t.TempDir()
	d := New(data)
	path := filepath.Join(data, "doc.md")
	rel := map[string]any{"kind": "about", "from": path, "to": "task:owner", "position": 3, "data": map[string]any{"source": "test"}}
	if err := NewRelations(data).Put(rel); err != nil {
		t.Fatal(err)
	}
	r, err := d.Apply(values.Change{Operation: "patch", Ref: path, Properties: map[string]any{"id": "custom", "kind": "research", "open_tasks": 99, "extra": []any{"a", "b"}}})
	if err != nil {
		t.Fatal(err)
	}
	if r.ID() != "custom" || r.Kind() != "research" {
		t.Fatalf("rekey/retype: %s %s", r.ID(), r.Kind())
	}
	r, err = New(data).Open("custom")
	if err != nil || r.Value("open_tasks") != float64(99) {
		t.Fatalf("persistent ordinary property: %v %v", r.Properties(), err)
	}
	rels, err := NewRelations(data).List()
	if err != nil || len(rels) != 1 || rels[0]["from"] != "custom" {
		t.Fatalf("relation rekey: %v %v", rels, err)
	}
	before, err := os.ReadFile(filepath.Join(data, "documents.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Open("custom"); err != nil {
		t.Fatal(err)
	}
	if _, err = NewRelations(data).List(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(data, "documents.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("read mutated metadata")
	}
}
func TestCollectionReportsReadFailures(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "broken.md")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	c := NewCollection(New(filepath.Join(root, "data")), values.Query{Roots: []string{root}}, func(root, path string) (values.Record, error) {
		return values.Record{}, fmt.Errorf("injected read failure")
	})
	c.Discover()
	page := c.Page(nil)
	if page.Coverage().Complete() || page.Coverage().Failed() != 1 || page.Coverage().Visited() != 1 || len(page.Diagnostics()) != 1 {
		t.Fatalf("coverage concealed failure: %+v", page)
	}
	if page.Diagnostics()[0].Path() != path {
		t.Fatal("failure path missing")
	}
}
func TestFilesLocksSerializeSeparateHandles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "counter.json")
	lock := filepath.Join(dir, "counter.lock")
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f := NewFiles()
			errs <- f.WithLock(lock, func() error {
				b, err := f.Read(path)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				var n int
				if len(b) > 0 {
					if err = json.Unmarshal(b, &n); err != nil {
						return err
					}
				}
				b, _ = json.Marshal(n + 1)
				return f.Write(path, b)
			})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	b, err := NewFiles().Read(path)
	if err != nil || string(b) != "20" {
		t.Fatalf("lost updates: %s %v", b, err)
	}
}

func TestAtomicWritePreservesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.md")
	link := filepath.Join(dir, "link.md")
	if err := os.WriteFile(target, []byte("old"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := NewFiles().Write(link, []byte("new")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink replaced: %v %v", info, err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "new" {
		t.Fatalf("target not written: %s %v", data, err)
	}
}

func TestRelationsAreAnEditableProperty(t *testing.T) {
	data := t.TempDir()
	d := New(data)
	r, err := d.Apply(values.Change{Operation: "adopt", Ref: "/document.md"})
	if err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{{"kind": "about", "from": r.ID(), "to": "task:one", "text": "editable", "position": 7}}
	if _, err = d.Apply(values.Change{Operation: "patch", Ref: r.ID(), Properties: map[string]any{"relations": rows}}); err != nil {
		t.Fatal(err)
	}
	got, err := NewRelations(data).List()
	if err != nil || len(got) != 1 || got[0]["text"] != "editable" {
		t.Fatalf("relation property ignored: %v %v", got, err)
	}
	if _, err = d.Apply(values.Change{Operation: "patch", Ref: r.ID(), Properties: map[string]any{"relations": []any{}}}); err != nil {
		t.Fatal(err)
	}
	got, err = NewRelations(data).List()
	if err != nil || len(got) != 0 {
		t.Fatalf("relation inverse ignored: %v %v", got, err)
	}
}

func TestEffectsRollbackTogetherWithMetadata(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.md")
	next := filepath.Join(dir, "new.md")
	if err := os.WriteFile(old, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	d := New(filepath.Join(dir, "metadata"))
	r, err := d.Apply(values.Change{Operation: "adopt", Ref: old})
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Apply(values.Change{Operation: "patch", Ref: r.ID(), Properties: map[string]any{"path": next, "title": "new"}, Effects: []values.Effect{{Operation: "move", From: old, To: next}, {Operation: "unknown"}}})
	if err == nil {
		t.Fatal("expected second effect to fail")
	}
	if _, err = os.Stat(old); err != nil {
		t.Fatalf("move did not roll back: %v", err)
	}
	r, err = d.Open(r.ID())
	if err != nil || r.Value("path") != old || r.Value("title") != nil {
		t.Fatalf("metadata changed despite failed effect: %v %v", r.Properties(), err)
	}
}

type publishedFailure struct{}

func (publishedFailure) Error() string   { return "injected sync after publication" }
func (publishedFailure) Published() bool { return true }
func TestPublishedMetadataDoesNotUndoEffects(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "metadata")
	old := filepath.Join(dir, "old.md")
	next := filepath.Join(dir, "new.md")
	if err := os.WriteFile(old, []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	e := newEngine(data)
	e.files = &Files{write: func(path string, b []byte) error {
		if err := NewFiles().Write(path, b); err != nil {
			return err
		}
		return publishedFailure{}
	}}
	_, err := e.apply(values.Change{Operation: "patch", Ref: old, Properties: map[string]any{"path": next}, Effects: []values.Effect{{Operation: "move", From: old, To: next}}})
	if !Published(err) {
		t.Fatalf("expected published error: %v", err)
	}
	if _, err = os.Stat(next); err != nil {
		t.Fatalf("published metadata lost effect: %v", err)
	}
	r, err := New(data).Open(next)
	if err != nil || r.Value("path") != next {
		t.Fatalf("metadata/file mismatch: %v %v", r.Properties(), err)
	}
}

func TestMissingConfiguredRootsReportIncompleteCoverage(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "missing")
	for _, q := range []values.Query{{Roots: []string{missing}}, {Roots: []string{missing}, ArchivedOnly: true, WithArchived: true}, {Projects: []string{missing}}, {Projects: []string{missing}, ArchivedOnly: true, WithArchived: true}} {
		page, err := New(filepath.Join(root, "metadata")).Query(q, nil)
		if err != nil {
			t.Fatal(err)
		}
		if page.Coverage().Complete() || page.Coverage().TotalKnown() || len(page.Diagnostics()) != 1 || page.Diagnostics()[0].Path() != missing {
			t.Fatalf("missing configured root concealed: %+v", page)
		}
	}
}
func TestAbsentDerivedSubpathsAreOptional(t *testing.T) {
	root := t.TempDir()
	for _, q := range []values.Query{{Roots: []string{root}, WithArchived: true}, {Projects: []string{root}, WithArchived: true}} {
		page, err := New(filepath.Join(root, "metadata")).Query(q, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !page.Coverage().Complete() || len(page.Diagnostics()) != 0 {
			t.Fatalf("optional derived subpath reported as required: %+v", page)
		}
	}
}
