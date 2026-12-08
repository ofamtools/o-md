package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testStore(t *testing.T) (*Store, string) {
	t.Helper()
	tmp := t.TempDir()
	root := filepath.Join(tmp, "docs")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	trashDir := filepath.Join(tmp, "trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	st := newStore()
	st.Data = filepath.Join(tmp, "data")
	st.Roots = []string{root}
	st.Env = func(string) (string, bool) { return "", false }
	st.Now = func() time.Time { return time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC) }
	st.Trash = func(p string) error {
		return os.Rename(p, filepath.Join(trashDir, filepath.Base(p)))
	}
	st.FromTrash = func(p string) string {
		cand := filepath.Join(trashDir, filepath.Base(p))
		if exists(cand) {
			return cand
		}
		return ""
	}
	return st, root
}

func TestStoreLifecycle(t *testing.T) {
	st, root := testStore(t)

	// Create never overwrites an existing file.
	r1, err := st.Create("plan", root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r1.ID, "md-") || filepath.Base(r1.Path) != "plan.md" {
		t.Fatalf("unexpected created row: %+v", r1)
	}
	r2, err := st.Create("plan", root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(r2.Path) != "plan-2.md" {
		t.Fatalf("expected plan-2.md, got %s", r2.Path)
	}

	// Rename keeps stable ID.
	renamed, err := st.Rename(r1.Path, "roadmap")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.ID != r1.ID || filepath.Base(renamed.Path) != "roadmap.md" {
		t.Fatalf("rename did not preserve ID: %+v vs %+v", renamed, r1)
	}
	resolved, err := st.Resolve(r1.ID)
	if err != nil || resolved != renamed.Path {
		t.Fatalf("resolve(%s) = %q, %v; want %q", r1.ID, resolved, err, renamed.Path)
	}

	// Archive and restore from .archive.
	arch, err := st.Archive(renamed.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	if !arch.Archived || !strings.Contains(arch.Path, string(filepath.Separator)+".archive"+string(filepath.Separator)) {
		t.Fatalf("expected archived path, got %+v", arch)
	}
	// HideArchived hides it from default List, shows in archivedOnly.
	active, err := st.List("", false)
	if err != nil || len(active) != 1 {
		t.Fatalf("expected 1 active doc, got %d (%v)", len(active), err)
	}
	onlyArch, err := st.List("", true)
	if err != nil || len(onlyArch) != 1 || onlyArch[0].ID != r1.ID {
		t.Fatalf("expected 1 archived doc, got %+v (%v)", onlyArch, err)
	}
	unarch, err := st.Archive(arch.Path, true)
	if err != nil || unarch.Archived || unarch.Path != renamed.Path {
		t.Fatalf("unarchive = %+v, %v", unarch, err)
	}

	// Trash and restore from fake system trash.
	if err := st.TrashDoc(unarch.Path); err != nil {
		t.Fatal(err)
	}
	if exists(unarch.Path) {
		t.Fatalf("file still exists after trash: %s", unarch.Path)
	}
	trashed, err := st.Trashed()
	if err != nil || len(trashed) != 1 || trashed[0].ID != r1.ID {
		t.Fatalf("trashed = %+v, %v", trashed, err)
	}
	restoredPath, err := st.Restore(r1.ID, "")
	if err != nil || restoredPath != unarch.Path || !exists(restoredPath) {
		t.Fatalf("restore = %q, %v", restoredPath, err)
	}
}

func TestNotesAndChecklist(t *testing.T) {
	st, root := testStore(t)
	body := "# Tasks\n\n- [ ] Ship v2\n- [x] Done item\n"
	row, err := st.Create("tasks", root, &body)
	if err != nil {
		t.Fatal(err)
	}

	// Add a note, list it, reply, resolve.
	id, err := changeNote(row.Path, noteOp{Item: "Ship v2", Text: "check smoke test", Author: "reviewer"})
	if err != nil || id == "" {
		t.Fatalf("add note: id=%q err=%v", id, err)
	}
	got, err := st.Row(row.Path)
	if err != nil || got.OpenTasks != 1 || got.OpenNotes != 1 {
		t.Fatalf("counts = tasks:%d notes:%d err:%v", got.OpenTasks, got.OpenNotes, err)
	}

	var buf bytes.Buffer
	if err := cmdNotes([]string{row.Path, "--format", "prompt"}, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "check smoke test") {
		t.Fatalf("prompt missing note: %s", buf.String())
	}

	if err := checkItem(row.Path, "Ship v2", true); err != nil {
		t.Fatal(err)
	}
	got, _ = st.Row(row.Path)
	if got.OpenTasks != 0 {
		t.Fatalf("expected 0 open tasks after check, got %d", got.OpenTasks)
	}
}

func TestScratchAndOpen(t *testing.T) {
	st, _ := testStore(t)
	st.Stdin = strings.NewReader("# Stdin Note\n\nhello\n")

	tgt, err := st.Open("-")
	if err != nil || !tgt.Scratch || !exists(tgt.Path) || tgt.Origin != "stdin" {
		t.Fatalf("open stdin = %+v, %v", tgt, err)
	}
	files, err := scratchFiles(st.dataDir())
	if err != nil || len(files) != 1 || files[0].First != "# Stdin Note" {
		t.Fatalf("scratchFiles = %+v, %v", files, err)
	}
	reopened, err := st.Reopen()
	if err != nil || reopened.Path != tgt.Path {
		t.Fatalf("reopen = %+v, %v", reopened, err)
	}
}

func TestCatalogAndQueryWireProtocol(t *testing.T) {
	st, root := testStore(t)
	body := "# Design Doc\n\n- [ ] Item A\n"
	if _, err := st.Create("design", root, &body); err != nil {
		t.Fatal(err)
	}

	// Catalog manifest matches ext.Manifest wire protocol.
	m := manifest()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["name"] != "o-md" {
		t.Fatalf("manifest name = %v", parsed["name"])
	}
	schemas, _ := parsed["schemas"].([]any)
	if len(schemas) != 1 || schemas[0].(map[string]any)["kind"] != "md.document" {
		t.Fatalf("unexpected schemas: %+v", schemas)
	}
	cmds, _ := parsed["commands"].([]any)
	if len(cmds) < 5 {
		t.Fatalf("expected commands in manifest, got %d", len(cmds))
	}

	// Query wire protocol: {"items": [...], "total": n}.
	qr, err := queryDocs(st, "design", false)
	if err != nil {
		t.Fatal(err)
	}
	if qr.Total != 1 || len(qr.Items) != 1 || qr.Items[0].Kind != "md.document" {
		t.Fatalf("queryDocs = %+v", qr)
	}
	if qr.Items[0].Fields["title"] != "Design Doc" || qr.Items[0].Fields["open_tasks"] != 1 {
		t.Fatalf("unexpected record fields: %+v", qr.Items[0].Fields)
	}
	wire, err := json.Marshal(qr.Items[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(wire), `"readOnly"`) {
		t.Fatalf("properties must be editable: %s", wire)
	}
}
