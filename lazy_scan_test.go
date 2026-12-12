package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ofam.dev/o-md/subsystems/values"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
)

func seedManyDocs(tb testing.TB, dir string, count int) {
	tb.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		tb.Fatal(err)
	}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < count; i++ {
		p := filepath.Join(dir, fmt.Sprintf("note-%04d.md", i))
		var body string
		if i%2 == 0 {
			body = fmt.Sprintf("# Heading Title %04d\n\nBody paragraph %d.\n", i, i)
		} else {
			body = fmt.Sprintf("---\n# comment inside frontmatter\ntitle: \"Frontmatter Title %04d\"\n---\n\nBody paragraph %d.\n", i, i)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			tb.Fatal(err)
		}
		ts := base.Add(time.Duration(i) * time.Second)
		if err := os.Chtimes(p, ts, ts); err != nil {
			tb.Fatal(err)
		}
	}
}

func TestSingleFileOpenSkipsBaseDirReads(t *testing.T) {
	st, root := testStore(t)
	seedManyDocs(t, root, 1200)

	target := filepath.Join(t.TempDir(), "small.md")
	if err := os.WriteFile(target, []byte("# Quick Target Note\n\nInstant first paint.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var reads atomic.Int64
	st.readFile = func(path string) (string, error) {
		reads.Add(1)
		return readText(path)
	}

	start := time.Now()
	env := newEnv(st, Config{Cwd: filepath.Dir(target), Getenv: func(string) string { return "" }})
	sh := newShell(env, target)
	d := newDriver(sh, 120, 32)
	frame := plain(sh.View().Content)
	elapsed := time.Since(start)

	a := appOf(sh.State)
	if got := reads.Load(); got != 1 {
		t.Fatalf("expected exactly 1 file read on single-file open, got %d (elapsed %s)", got, elapsed)
	}
	if !a.RootsDeferred || len(a.Docs) != 1 || a.Focus != nodeReader || a.ReaderPath != target {
		t.Fatalf("unexpected single-file state: deferred=%v docs=%d focus=%s reader=%s", a.RootsDeferred, len(a.Docs), a.Focus, a.ReaderPath)
	}
	if a.Reader.Title != "Quick Target Note" || !strings.Contains(frame, "Instant first paint.") {
		t.Fatalf("target file not rendered immediately: title=%q", a.Reader.Title)
	}

	// Switching to the list discovers base dirs without reading all 1,200 files.
	d.keys("tab")
	a = appOf(sh.State)
	if a.RootsDeferred || len(a.Docs) != 1201 {
		t.Fatalf("tab did not populate deferred roots: deferred=%v docs=%d", a.RootsDeferred, len(a.Docs))
	}
	if got := reads.Load(); got > 60 {
		t.Fatalf("switching to list read too many files synchronously: %d of 1201", got)
	}
}

func TestWorkspaceInitReadsOnlyVisibleWindowAndHydratesLazily(t *testing.T) {
	st, root := testStore(t)
	st.CacheDir = t.TempDir()
	seedManyDocs(t, root, 1200)

	var reads atomic.Int64
	st.readFile = func(path string) (string, error) {
		reads.Add(1)
		return readText(path)
	}

	env := newEnv(st, Config{Cwd: root, Getenv: func(string) string { return "" }})
	sh := newShell(env, "")
	d := newDriver(sh, 120, 32)
	_ = sh.View().Content

	a := appOf(sh.State)
	if len(a.Docs) != 1200 {
		t.Fatalf("expected 1200 discovered docs, got %d", len(a.Docs))
	}
	initReads := reads.Load()
	if initReads == 0 || initReads > 50 {
		t.Fatalf("expected only visible viewport reads on init, got %d of 1200", initReads)
	}
	// Newest doc (note-1199.md) is at the top and hydrated with its frontmatter title.
	if a.Docs[0].Title != "Frontmatter Title 1199" {
		t.Fatalf("top visible doc title = %q, want Frontmatter Title 1199", a.Docs[0].Title)
	}
	// Far-off doc (note-0000.md, index 1199) starts with instant filename title.
	if a.Docs[1199].Title != "note-0000" {
		t.Fatalf("unhydrated bottom doc title = %q, want filename note-0000", a.Docs[1199].Title)
	}

	// Jumping to bottom lazily hydrates the newly visible bottom window.
	d.keys("G")
	a = appOf(sh.State)
	if a.Docs[1199].Title != "Heading Title 0000" {
		t.Fatalf("bottom doc not hydrated on scroll: got %q", a.Docs[1199].Title)
	}
	if afterScroll := reads.Load(); afterScroll > 100 {
		t.Fatalf("scroll hydrated too many files: %d of 1200", afterScroll)
	}

	// Background hydration command populates all remaining rows and persists cache.
	d.send(core.CommandEvent{Command: core.Command{ID: "index.hydrate"}})
	a = appOf(sh.State)
	if a.hasUnhydrated() {
		t.Fatalf("expected all docs hydrated after index.hydrate")
	}
	if a.Docs[600].Title == "note-0599" {
		t.Fatalf("middle doc not hydrated by background pass: %q", a.Docs[600].Title)
	}
	if _, err := os.Stat(filepath.Join(st.CacheDir, "index-cache.json")); err != nil {
		t.Fatalf("expected persisted index cache: %v", err)
	}
	if _, err := os.Stat(st.Data); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lazy scan created metadata dir %s: %v", st.Data, err)
	}
}

func TestIndexCacheHitsAndInvalidatesByModTimeAndSize(t *testing.T) {
	st1, root := testStore(t)
	cache := t.TempDir()
	st1.CacheDir = cache
	seedManyDocs(t, root, 100)

	// Populate and persist cache via first store.
	rows1, err := st1.List("", false)
	if err != nil || len(rows1) != 100 {
		t.Fatalf("List = %d, %v", len(rows1), err)
	}
	for _, r := range rows1 {
		if _, _, err := st1.hydrateSummary(r.Path); err != nil {
			t.Fatal(err)
		}
	}
	st1.saveCache()

	// Second store loads disk cache and reads 0 files on List while getting real titles.
	st2, _ := testStore(t)
	st2.Roots = []string{root}
	st2.CacheDir = cache
	var reads atomic.Int64
	st2.readFile = func(path string) (string, error) {
		reads.Add(1)
		return readText(path)
	}

	rows2, err := st2.List("", false)
	if err != nil || len(rows2) != 100 {
		t.Fatalf("cached List = %d, %v", len(rows2), err)
	}
	if got := reads.Load(); got != 0 {
		t.Fatalf("expected 0 reads on warm cache hit, got %d", got)
	}
	if rows2[0].Title != "Frontmatter Title 0099" || rows2[99].Title != "Heading Title 0000" {
		t.Fatalf("cached titles mismatch: first=%q last=%q", rows2[0].Title, rows2[99].Title)
	}

	// Changing one file invalidates only that file's (modTime, size) entry.
	changed := filepath.Join(root, "note-0000.md")
	if err := os.WriteFile(changed, []byte("# Updated Heading Title\n\nExtra text to change size.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	row, err := st2.Row(changed)
	if err != nil {
		t.Fatal(err)
	}
	if row.Title != "Updated Heading Title" {
		t.Fatalf("invalidated file title = %q, want Updated Heading Title", row.Title)
	}
	if got := reads.Load(); got != 1 {
		t.Fatalf("expected exactly 1 read for modified file, got %d", got)
	}
}

func TestListAndQuerySkipBulkContentReads(t *testing.T) {
	st, root := testStore(t)
	seedManyDocs(t, root, 1200)

	var reads atomic.Int64
	st.readFile = func(path string) (string, error) {
		reads.Add(1)
		return readText(path)
	}

	rows, err := st.List("", false)
	if err != nil || len(rows) != 1200 {
		t.Fatalf("List = %d, %v", len(rows), err)
	}
	if got := reads.Load(); got != 0 {
		t.Fatalf("List read %d files synchronously; want 0", got)
	}

	qrAll, err := queryDocs(st, "", false)
	if err != nil || qrAll.Total != 1200 {
		t.Fatalf("queryDocs('') = %d, %v", qrAll.Total, err)
	}
	if got := reads.Load(); got != 0 {
		t.Fatalf("unfiltered queryDocs read %d files synchronously; want 0", got)
	}

	p := values.NewPagination(0, 20)
	qrPage, err := queryDocsPage(st, "", false, &p)
	if err != nil || len(qrPage.Items) != 20 {
		t.Fatalf("paginated queryDocs = %d, %v", len(qrPage.Items), err)
	}
	if got := reads.Load(); got != 20 {
		t.Fatalf("paginated queryDocs(limit=20) read %d files; want 20", got)
	}
}

func TestLazyScanOptOutSetting(t *testing.T) {
	st, root := testStore(t)
	seedManyDocs(t, root, 30)
	target := filepath.Join(t.TempDir(), "single.md")
	if err := os.WriteFile(target, []byte("# Single\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	set, err := config.LoadSettings([]byte(`{"docs.lazy-scan": false}`), defaultSettings)
	if err != nil {
		t.Fatal(err)
	}
	env := newEnv(st, Config{Cwd: root, Settings: set, Getenv: func(string) string { return "" }})
	sh := newShell(env, target)
	a := appOf(sh.State)
	if a.RootsDeferred || len(a.Docs) != 31 {
		t.Fatalf("opt-out docs.lazy-scan=false should eagerly load all docs: deferred=%v len=%d", a.RootsDeferred, len(a.Docs))
	}
	if a.hasUnhydrated() {
		t.Fatalf("opt-out docs.lazy-scan=false should hydrate all rows eagerly")
	}
}

func TestDocTitleFrontmatterAndComments(t *testing.T) {
	cases := []struct {
		name string
		src  string
		path string
		want string
	}{
		{"h1", "# Alpha Heading\n\nBody\n", "/tmp/a.md", "Alpha Heading"},
		{"frontmatter only", "---\n# yaml comment\ntitle: \"Frontmatter Doc\"\n---\n\nBody text\n", "/tmp/b.md", "Frontmatter Doc"},
		{"frontmatter apostrophe", "---\ntitle: \"Owner's Guide\"\n---\n\nBody\n", "/tmp/c.md", "Owner's Guide"},
		{"frontmatter skips comment finds h1", "---\n# not a heading\nauthor: owner\n---\n\n# Real Heading\n", "/tmp/d.md", "Real Heading"},
		{"fallback basename", "Plain text without heading.\n", "/tmp/plain-notes.md", "plain-notes"},
	}
	for _, tc := range cases {
		if got := docTitle(tc.src, tc.path); got != tc.want {
			t.Errorf("%s: docTitle = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func BenchmarkSingleFileOpenWith1200BaseFiles(b *testing.B) {
	tmp := b.TempDir()
	root := filepath.Join(tmp, "docs")
	seedManyDocs(b, root, 1200)
	target := filepath.Join(tmp, "target.md")
	if err := os.WriteFile(target, []byte("# Small Target\n\nFast open.\n"), 0o600); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := newStore()
		st.Data = filepath.Join(tmp, "data")
		st.Roots = []string{root}
		st.Env = func(string) (string, bool) { return "", false }
		env := newEnv(st, Config{Cwd: tmp, Getenv: func(string) string { return "" }})
		sh := newShell(env, target)
		_ = sh.View()
	}
}

func BenchmarkWorkspaceInitWith1200Files(b *testing.B) {
	tmp := b.TempDir()
	root := filepath.Join(tmp, "docs")
	seedManyDocs(b, root, 1200)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := newStore()
		st.Data = filepath.Join(tmp, "data")
		st.Roots = []string{root}
		st.Env = func(string) (string, bool) { return "", false }
		env := newEnv(st, Config{Cwd: root, Getenv: func(string) string { return "" }})
		sh := newShell(env, "")
		_ = sh.View()
	}
}
