package delivery

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ofam.dev/o-md/subsystems/annotations"
	"ofam.dev/o-md/subsystems/documents"
	"ofam.dev/o-md/subsystems/formats"
)

type transportProbe struct {
	mu      sync.Mutex
	sent    int
	failure error
	after   func()
}

func (p *transportProbe) Send(_, _ string, _ bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failure != nil {
		return p.failure
	}
	p.sent++
	if p.after != nil {
		p.after()
	}
	return nil
}
func (p *transportProbe) count() int { p.mu.Lock(); defer p.mu.Unlock(); return p.sent }

type failingFiles struct {
	files  Persistence
	target string
	fail   bool
}

func (f *failingFiles) Read(path string) ([]byte, error) { return f.files.Read(path) }
func (f *failingFiles) Write(path string, data []byte) error {
	if f.fail && path == f.target {
		f.fail = false
		return errors.New("simulated Markdown write failure")
	}
	return f.files.Write(path, data)
}
func (f *failingFiles) WithLock(path string, fn func() error) error {
	return f.files.WithLock(path, fn)
}
func fixture(t *testing.T) (string, string, string, Plan) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	ledger := filepath.Join(dir, "metadata", "delivery-receipts.json")
	source := "- first\n  > **owner** 2026-12-08: please fix\n- second\n  > **owner** 2026-12-08: another note\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	note := formats.Parse(source).Notes()[0]
	ids := []string{note.ID()}
	snapshot, err := annotations.NewSnapshot(formats.Parse(source), ids)
	if err != nil {
		t.Fatal(err)
	}
	return path, ledger, source, Plan{Path: path, NoteIDs: ids, Prompt: "selected first note", Pane: "pane", Reconcile: func(source string) (string, error) { return snapshot.Mark(formats.Parse(source)) }}
}
func TestReceiptSurvivesFailedMarkAndRestart(t *testing.T) {
	path, ledger, _, plan := fixture(t)
	transport := &transportProbe{}
	files := &failingFiles{files: documents.NewFiles(), target: path, fail: true}
	if _, err := New(files, transport, ledger).Send(plan); err == nil {
		t.Fatal("expected Markdown write failure")
	}
	if _, err := os.Stat(ledger); err != nil {
		t.Fatalf("receipt not durable: %v", err)
	}
	if _, err := New(documents.NewFiles(), transport, ledger).Send(plan); err != nil {
		t.Fatal(err)
	}
	if transport.count() != 1 {
		t.Fatalf("dispatches=%d", transport.count())
	}
	source, _ := os.ReadFile(path)
	notes := formats.Parse(string(source)).Notes()
	if !notes[0].Sent() || notes[1].Sent() {
		t.Fatalf("wrong notes marked: %s", source)
	}
}
func TestDispatchFailureLeavesDocumentAndLedgerUnchanged(t *testing.T) {
	path, ledger, source, plan := fixture(t)
	transport := &transportProbe{failure: errors.New("transport failed")}
	if _, err := New(documents.NewFiles(), transport, ledger).Send(plan); err == nil {
		t.Fatal("expected dispatch failure")
	}
	data, _ := os.ReadFile(path)
	if string(data) != source {
		t.Fatalf("Markdown changed: %s", data)
	}
	if _, err := os.Stat(ledger); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("receipt unexpectedly exists: %v", err)
	}
}
func TestConcurrentTupleDispatchesOnce(t *testing.T) {
	_, ledger, _, plan := fixture(t)
	transport := &transportProbe{}
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := New(documents.NewFiles(), transport, ledger).Send(plan)
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if transport.count() != 1 {
		t.Fatalf("dispatches=%d", transport.count())
	}
}
func TestSnapshotReconcilesReorderAndRejectsEditedNote(t *testing.T) {
	for _, edited := range []bool{false, true} {
		t.Run(map[bool]string{false: "reordered", true: "edited"}[edited], func(t *testing.T) {
			path, ledger, source, plan := fixture(t)
			updated := "- second\n  > **owner** 2026-12-08: another note\n- first\n  > **owner** 2026-12-08: please fix\n"
			if edited {
				updated = strings.Replace(source, "please fix", "new text", 1)
			}
			transport := &transportProbe{after: func() {
				if err := os.WriteFile(path, []byte(updated), 0600); err != nil {
					t.Error(err)
				}
			}}
			_, err := New(documents.NewFiles(), transport, ledger).Send(plan)
			if edited && err == nil {
				t.Fatal("edited selected note must retain receipt without marking unrelated text")
			}
			if !edited && err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			notes := formats.Parse(string(data)).Notes()
			if edited {
				if string(data) != updated {
					t.Fatalf("edited source changed: %s", data)
				}
			} else if notes[0].Sent() || !notes[1].Sent() {
				t.Fatalf("ordinal note marked after reorder: %s", data)
			}
			if _, err := os.Stat(ledger); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestReceiptKeyIncludesPayloadAndCanonicalNoteSet(t *testing.T) {
	a := NewReceipt(Plan{Path: "/doc", NoteIDs: []string{"2", "1"}, Prompt: "payload"})
	b := NewReceipt(Plan{Path: "/doc", NoteIDs: []string{"1", "2"}, Prompt: "payload"})
	c := NewReceipt(Plan{Path: "/doc", NoteIDs: []string{"1", "2"}, Prompt: "changed"})
	if a.Key() != b.Key() || a.Key() == c.Key() {
		t.Fatal("receipt tuple identity is incorrect")
	}
}
