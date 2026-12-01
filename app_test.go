package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/tutorial"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/table"
)

func TestSmokeAndCLISubcommands(t *testing.T) {
	// --smoke runs cleanly in headless mode.
	var out, errBuf bytes.Buffer
	if code := run([]string{"--smoke"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("--smoke exited %d: %s\n%s", code, errBuf.String(), out.String())
	}
	if !strings.Contains(out.String(), "smoke:") || strings.Contains(out.String(), "FAIL") {
		t.Fatalf("unexpected smoke output:\n%s", out.String())
	}

	// --version
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--version"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("--version exited %d", code)
	}
	if !strings.Contains(out.String(), "o-md "+Version) {
		t.Fatalf("version output = %q", out.String())
	}

	// catalog
	out.Reset()
	if code := run([]string{"catalog"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("catalog exited %d: %s", code, errBuf.String())
	}
	var cat manifestDoc
	if err := json.Unmarshal(out.Bytes(), &cat); err != nil || cat.Name != "o-md" || len(cat.Schemas) != 1 {
		t.Fatalf("catalog JSON invalid: %v %+v", err, cat)
	}

	// Isolated temp root for CLI subcommands: new, list, show, query, scratch.
	tmp := t.TempDir()
	root := filepath.Join(tmp, "docs")
	data := filepath.Join(tmp, "data")
	t.Setenv("O_MD_ROOTS", root)
	t.Setenv("MTM_PROJECT_DIRS", "")

	out.Reset()
	if code := run([]string{"--data", data, "new", "hello", "--root", root}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("new exited %d: %s", code, errBuf.String())
	}
	var created docRow
	if err := json.Unmarshal(out.Bytes(), &created); err != nil || created.Title != "hello" {
		t.Fatalf("new output = %s (%v)", out.String(), err)
	}

	out.Reset()
	if code := run([]string{"--data", data, "list", "--format", "json"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("list exited %d: %s", code, errBuf.String())
	}
	var listed []docRow
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("list output = %s (%v)", out.String(), err)
	}

	out.Reset()
	if code := run([]string{"--data", data, "show", created.ID}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("show exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "# hello") {
		t.Fatalf("show output = %q", out.String())
	}

	out.Reset()
	if code := run([]string{"--data", data, "query", "hello"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("query exited %d: %s", code, errBuf.String())
	}
	var qr queryResult
	if err := json.Unmarshal(out.Bytes(), &qr); err != nil || qr.Total != 1 || qr.Items[0].Kind != "md.document" {
		t.Fatalf("query output = %s (%v)", out.String(), err)
	}
}

func TestTUIActionsAndReadline(t *testing.T) {
	st, root := testStore(t)
	root2 := filepath.Join(filepath.Dir(root), "notes")
	if err := os.MkdirAll(root2, 0o755); err != nil {
		t.Fatal(err)
	}
	st.Roots = []string{root, root2}
	b1 := "# First\n\nBody one.\n"
	b2 := "# Second\n\nBody two.\n"
	if _, err := st.Create("first", root, &b1); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Create("second", root2, &b2); err != nil {
		t.Fatal(err)
	}

	env := newEnv(st, Config{
		Cwd:    root,
		Getenv: func(k string) string { return map[string]string{"EDITOR": "true"}[k] },
	})
	sh := newShell(env, "")
	d := newDriver(sh, 120, 32)
	app := func() App { return appOf(sh.State) }

	// Filter with Readline ctrl+u (kill line).
	d.keys("/")
	d.typeText("Second")
	if app().filteredCount() != 1 {
		t.Fatalf("expected 1 match for Second, got %d", app().filteredCount())
	}
	d.keys("ctrl+u")
	if app().Query != "" || app().filteredCount() != 2 {
		t.Fatalf("ctrl+u did not clear query: %q", app().Query)
	}
	d.keys("enter")
	if app().Typing {
		t.Fatalf("enter should exit filter typing")
	}

	// Namespace (root) picker.
	d.keys("g", "n")
	if len(sh.State.Modals) != 1 || sh.State.Modals[0].ID != modalChoose {
		t.Fatalf("expected choose modal, got %+v", sh.State.Modals)
	}
	d.keys("down", "enter")
	if app().NS == "" || app().filteredCount() != 1 {
		t.Fatalf("namespace filter did not narrow list: ns=%q rows=%d", app().NS, app().filteredCount())
	}
	// Reset to All roots.
	d.keys("g", "n", "enter")
	if app().NS != "" || app().filteredCount() != 2 {
		t.Fatalf("resetting namespace failed: ns=%q rows=%d", app().NS, app().filteredCount())
	}

	// Create a new document via form modal (`a`).
	d.keys("a")
	if len(sh.State.Modals) != 1 || sh.State.Modals[0].ID != modalForm {
		t.Fatalf("expected form modal on a")
	}
	d.typeText("third")
	d.keys("enter")
	if len(app().Docs) != 3 {
		t.Fatalf("expected 3 docs after create, got %d (status: %s)", len(app().Docs), app().Status)
	}

	// Rename the focused doc (`third.md` -> `third-renamed.md`).
	d.keys("r", "ctrl+u")
	d.typeText("third-renamed")
	d.keys("enter")
	cur := app()
	row, ok := cur.focusedDoc()
	if !ok || filepath.Base(row.Path) != "third-renamed.md" {
		t.Fatalf("rename failed: %+v (status: %s)", row, app().Status)
	}

	// Trash requires confirmation (`d d` twice), then restore via `g u`.
	d.keys("d", "d")
	if len(app().Docs) != 3 {
		t.Fatalf("first d d should only ask for confirmation")
	}
	d.keys("d", "d")
	if len(app().Docs) != 2 {
		t.Fatalf("second d d should trash doc, got %d docs (status: %s)", len(app().Docs), app().Status)
	}
	d.keys("g", "u", "enter")
	if len(app().Docs) != 3 {
		t.Fatalf("g u should restore doc, got %d docs (status: %s)", len(app().Docs), app().Status)
	}

	// Sort reverse (`S`).
	d.keys("s", "S")
	if app().List.SortDir != table.SortDesc {
		t.Fatalf("expected descending sort, got %v", app().List.SortDir)
	}

	// Open in editor (`e`) emits ExecEffect.
	d.keys("e")
	hasExec := false
	for _, ef := range sh.LastEffects {
		if ex, ok := ef.(core.ExecEffect); ok && ex.Name == "true" {
			hasExec = true
		}
	}
	if !hasExec {
		t.Fatalf("expected ExecEffect from e, got %+v", sh.LastEffects)
	}
}

// A GFM table in a document reaches the reader as an aligned grid, not as
// its source pipes.
func TestReaderRendersGFMTable(t *testing.T) {
	st, root := testStore(t)
	body := "# Fruit\n\n| Name | Count |\n| --- | ---: |\n| apple | 3 |\n| banana | 12 |\n"
	if _, err := st.Create("fruit", root, &body); err != nil {
		t.Fatal(err)
	}
	env := newEnv(st, Config{Cwd: root, Getenv: func(string) string { return "" }})
	sh := newShell(env, "")
	newDriver(sh, 120, 32)

	frame, _ := ui.Render(env.view(sh.State), env.Theme, nodeReader, 120, 32)
	screen := tutorial.StripANSI(frame.ANSI)
	for _, want := range []string{"Name   │ Count", "─┼─", "apple  │     3", "banana │    12"} {
		if !strings.Contains(screen, want) {
			t.Errorf("reader frame lacks %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "| ---") || strings.Contains(screen, "| apple") {
		t.Errorf("reader frame shows the table's source pipes:\n%s", screen)
	}
}
