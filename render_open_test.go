package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/ochazuke/core"
)

func TestRenderHTML(t *testing.T) {
	src := "# Design <Doc>\n\nSee [guide](<guides/a b.md#setup>), [top](#design-doc), [site](https://example.com) and ![shot](img/x.png).\n\n- [x] done\n- [ ] open\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n<script>alert(1)</script>\n"
	page, err := renderHTML(webDoc{Text: src, Name: "design.md", Dir: "/docs/plans"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<!doctype html>",
		"<title>Design &lt;Doc&gt;</title>",
		"<style>", "--accent",
		`<h1 id="design-doc">`,
		`href="/docs/plans/guides/a%20b.md#setup"`,
		`href="#design-doc"`,
		`href="https://example.com"`,
		`src="/docs/plans/img/x.png"`,
		`type="checkbox"`,
		"<table>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "<script>") {
		t.Error("raw HTML from the source reached the page")
	}

	// With no directory the links stay as written; --title wins over the heading.
	page, err = renderHTML(webDoc{Text: "[a](b.md)\n", Name: "stdin", Title: "Mine"})
	if err != nil || !strings.Contains(page, `href="b.md"`) || !strings.Contains(page, "<title>Mine</title>") {
		t.Fatalf("page = %s (%v)", page, err)
	}
	if page, _ = renderHTML(webDoc{Text: "plain\n", Name: "stdin"}); !strings.Contains(page, "<title>stdin</title>") {
		t.Fatalf("a page with no heading is titled by its name:\n%s", page)
	}
}

// viewerCLI is a cli over a temp store whose browser only records targets.
func viewerCLI(t *testing.T, stdin string) (c *cli, out *bytes.Buffer, opened *[]string, root string) {
	t.Helper()
	st, root := testStore(t)
	out, opened = &bytes.Buffer{}, &[]string{}
	c = &cli{st: st, stdin: strings.NewReader(stdin), stdout: out, browse: func(target string) error {
		*opened = append(*opened, target)
		return nil
	}}
	return c, out, opened, root
}

func TestRenderCommand(t *testing.T) {
	c, out, opened, root := viewerCLI(t, "# Piped\n")
	body := "# Plan\n\nText.\n"
	row, err := c.st.Create("plan", root, &body)
	if err != nil {
		t.Fatal(err)
	}

	// By id, to stdout.
	if err := c.render([]string{row.ID}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "<title>Plan</title>") || !strings.Contains(out.String(), "<p>Text.</p>") {
		t.Fatalf("render output:\n%s", out.String())
	}

	// By path, to --out: the file holds the page and the path is printed.
	out.Reset()
	file := filepath.Join(t.TempDir(), "site", "plan.html")
	if err := c.render([]string{row.Path, "--out", file, "--title", "Named"}); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(page), "<title>Named</title>") {
		t.Fatalf("--out file = %s (%v)", page, err)
	}
	if strings.TrimSpace(out.String()) != file {
		t.Fatalf("render --out printed %q, want %q", out.String(), file)
	}

	// Standard input.
	out.Reset()
	if err := c.render([]string{"-"}); err != nil || !strings.Contains(out.String(), "<title>Piped</title>") {
		t.Fatalf("render - = %s (%v)", out.String(), err)
	}

	if err := c.render(nil); err == nil {
		t.Fatal("render with no document must fail")
	}
	if err := c.render([]string{filepath.Join(root, "nosuch.md")}); err == nil {
		t.Fatal("render of a missing file must fail")
	}
	if len(*opened) != 0 {
		t.Fatalf("render opened the viewer: %v", *opened)
	}
}

func TestOpenCommand(t *testing.T) {
	c, out, opened, root := viewerCLI(t, "# Piped\n")
	body := "# Plan\n"
	row, err := c.st.Create("plan", root, &body)
	if err != nil {
		t.Fatal(err)
	}

	// open = render under the data directory + open that page.
	if err := c.open([]string{row.Path}); err != nil {
		t.Fatal(err)
	}
	if len(*opened) != 1 || filepath.Dir((*opened)[0]) != filepath.Join(c.st.dataDir(), "rendered") {
		t.Fatalf("opened = %v", *opened)
	}
	target := (*opened)[0]
	if page, err := os.ReadFile(target); err != nil || !strings.Contains(string(page), "<title>Plan</title>") {
		t.Fatalf("rendered page = %s (%v)", page, err)
	}
	if strings.TrimSpace(out.String()) != target {
		t.Fatalf("open printed %q, want %q", out.String(), target)
	}

	// The same document reopens the same page; another document gets its own.
	if err := c.open([]string{row.ID, "--title", "Again"}); err != nil || (*opened)[1] != target {
		t.Fatalf("reopen = %v (%v)", *opened, err)
	}
	if page, _ := os.ReadFile(target); !strings.Contains(string(page), "<title>Again</title>") {
		t.Fatalf("reopen did not render again:\n%s", page)
	}
	if err := c.open([]string{"-"}); err != nil || (*opened)[2] == target {
		t.Fatalf("open - = %v (%v)", *opened, err)
	}

	// --no-render opens the named file as it is, and writes nothing.
	made := filepath.Join(t.TempDir(), "made.html")
	if err := os.WriteFile(made, []byte("<p>made</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.open([]string{"--no-render", made}); err != nil || (*opened)[3] != made {
		t.Fatalf("open --no-render = %v (%v)", *opened, err)
	}
	if page, _ := os.ReadFile(made); string(page) != "<p>made</p>" {
		t.Fatalf("--no-render changed the file: %s", page)
	}
	if err := c.open([]string{"--no-render", filepath.Join(root, "nosuch.html")}); err == nil || len(*opened) != 4 {
		t.Fatalf("--no-render of a missing file: %v, opened %v", err, *opened)
	}

	// A viewer that does not start is the command's error.
	c.browse = func(string) error { return errors.New("no display") }
	if err := c.open([]string{row.Path}); err == nil || !strings.Contains(err.Error(), "no display") {
		t.Fatalf("open with a failing viewer = %v", err)
	}
}

// open reuses the mtm daemon's page when there is one, and every way of
// saying "static" skips the lookup.
func TestOpenDaemon(t *testing.T) {
	c, out, opened, root := viewerCLI(t, "# Piped\n")
	body := "# Plan\n"
	row, err := c.st.Create("plan", root, &body)
	if err != nil {
		t.Fatal(err)
	}
	const live = "http://127.0.0.1:7777/md?path=plan"
	var asked []string
	serving := true
	c.daemonURL = func(path string) (string, bool) {
		asked = append(asked, path)
		if !serving {
			return "", false
		}
		return live, true
	}
	rendered := filepath.Join(c.st.dataDir(), "rendered")
	open := func(args ...string) string {
		t.Helper()
		out.Reset()
		if err := c.open(args); err != nil {
			t.Fatal(err)
		}
		got := strings.TrimSpace(out.String())
		if last := (*opened)[len(*opened)-1]; last != got {
			t.Fatalf("open %v opened %q but printed %q", args, last, got)
		}
		return got
	}
	static := func(what, got string, asks int) {
		t.Helper()
		if filepath.Dir(got) != rendered || !exists(got) || len(asked) != asks {
			t.Fatalf("%s: opened %q, asked the daemon %v (want %d asks)", what, got, asked, asks)
		}
	}

	// A serving daemon: its URL by id or by path, and no page is written.
	for _, word := range []string{row.ID, row.Path} {
		if got := open(word); got != live {
			t.Fatalf("open %s = %q, want %q", word, got, live)
		}
	}
	if len(asked) != 2 || asked[0] != row.Path || asked[1] != row.Path || exists(rendered) {
		t.Fatalf("asked = %v, rendered dir exists = %v", asked, exists(rendered))
	}

	// No daemon: the rendered page.
	serving = false
	static("no daemon", open(row.Path), 3)
	serving = true

	// --static, the setting, $O_MD_STATIC, standard input and --no-render
	// never ask.
	static("--static", open("--static", row.Path), 3)
	c.static = true
	static("web.useDaemon off", open(row.Path), 3)
	c.static = false
	c.st.Env = func(k string) (string, bool) { return map[string]string{"O_MD_STATIC": "1"}[k], k == "O_MD_STATIC" }
	static("O_MD_STATIC=1", open(row.Path), 3)
	c.st.Env = func(k string) (string, bool) { return map[string]string{"O_MD_STATIC": "0"}[k], k == "O_MD_STATIC" }
	if got := open(row.Path); got != live {
		t.Fatalf("O_MD_STATIC=0 = %q, want %q", got, live)
	}
	static("stdin", open("-"), 4)
	if got := open("--no-render", row.Path); got != row.Path || len(asked) != 4 {
		t.Fatalf("--no-render = %q, asked %v", got, asked)
	}

	// A missing document is still an error, not a question for the daemon.
	if err := c.open([]string{filepath.Join(root, "nosuch.md")}); err == nil || len(asked) != 4 {
		t.Fatalf("open of a missing file: %v, asked %v", err, asked)
	}
}

func TestMtmDaemonWebURL(t *testing.T) {
	fake := filepath.Join(t.TempDir(), "mtm")
	t.Setenv("O_MD_MTM", fake)
	for _, tc := range []struct {
		script, want string
		ok           bool
	}{
		{`echo "  http://127.0.0.1:7777/md?path=$3  "`, "http://127.0.0.1:7777/md?path=/d/a.md", true},
		{`echo https://host/md`, "https://host/md", true},
		{`echo http://stale/md; exit 1`, "", false},
		{`echo no daemon running`, "", false},
		{`exec sleep 5`, "", false},
	} {
		if err := os.WriteFile(fake, []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got, ok := mtmDaemonWebURL("/d/a.md"); got != tc.want || ok != tc.ok {
			t.Errorf("%s: %q %v, want %q %v", tc.script, got, ok, tc.want, tc.ok)
		}
	}
	t.Setenv("O_MD_MTM", fake+"-missing")
	if got, ok := mtmDaemonWebURL("/d/a.md"); ok {
		t.Errorf("no mtm: %q", got)
	}
}

func TestBrowserCommand(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }
	for _, tc := range []struct{ platform, browser, want string }{
		{"darwin", "", "open /p.html"},
		{"linux", "", "xdg-open /p.html"},
		{"linux", `firefox --new-tab`, "firefox --new-tab /p.html"},
	} {
		argv, err := browserCommand(tc.platform, env(tc.browser), "/p.html")
		if err != nil || strings.Join(argv, " ") != tc.want {
			t.Errorf("%s $BROWSER=%q: %v (%v), want %s", tc.platform, tc.browser, argv, err, tc.want)
		}
	}
	if _, err := browserCommand("plan9", env(""), "/p.html"); err == nil {
		t.Error("an unknown platform with no $BROWSER must fail")
	}
}

// The verbs are reachable through the real command line, the catalog and
// the TUI, and the command line never starts a real browser here.
func TestWebViewerSurfaces(t *testing.T) {
	var started [][]string
	old := browseRun
	browseRun = func(name string, args ...string) error {
		started = append(started, append([]string{name}, args...))
		return nil
	}
	t.Cleanup(func() { browseRun = old })
	t.Setenv("BROWSER", "viewer")

	// mtm is a script here, never the real one: first one with no daemon.
	tmp := t.TempDir()
	fake := filepath.Join(tmp, "mtm")
	fakeMtm := func(script string) {
		t.Helper()
		if err := os.WriteFile(fake, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fakeMtm("exit 1")
	t.Setenv("O_MD_MTM", fake)
	t.Setenv("O_MD_STATIC", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	doc := filepath.Join(tmp, "note.md")
	if err := os.WriteFile(doc, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(tmp, "data")
	var out, errBuf bytes.Buffer
	if code := run([]string{"--data", data, "render", doc}, strings.NewReader(""), &out, &errBuf); code != 0 || !strings.Contains(out.String(), "<title>Note</title>") {
		t.Fatalf("render exited %d: %s\n%s", code, errBuf.String(), out.String())
	}
	out.Reset()
	if code := run([]string{"--data", data, "open", doc}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("open exited %d: %s", code, errBuf.String())
	}
	target := strings.TrimSpace(out.String())
	if len(started) != 1 || strings.Join(started[0], " ") != "viewer "+target || !exists(target) {
		t.Fatalf("started = %v, printed %q", started, target)
	}

	// A daemon that serves the document: its URL is opened and printed.
	fakeMtm(`[ "$1 $2" = "web url" ] && echo "http://127.0.0.1:7777/md?path=$3"`)
	out.Reset()
	if code := run([]string{"--data", data, "open", doc}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("open exited %d: %s", code, errBuf.String())
	}
	live := "http://127.0.0.1:7777/md?path=" + doc
	if strings.TrimSpace(out.String()) != live || len(started) != 2 || strings.Join(started[1], " ") != "viewer "+live {
		t.Fatalf("started = %v, printed %q, want %q", started, out.String(), live)
	}
	// "web.useDaemon": false in settings.json: the static page again.
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir(), "settings.json"), []byte(`{"web.useDaemon": false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"--data", data, "open", doc}, strings.NewReader(""), &out, &errBuf); code != 0 || strings.TrimSpace(out.String()) != target {
		t.Fatalf("open with web.useDaemon off exited %d, printed %q, want %q", code, out.String(), target)
	}

	cli := map[string]string{}
	for _, c := range manifest().Commands {
		cli[c.ID], _ = c.Meta["cli"].(string)
	}
	if cli["md.document.render"] != "o-md render" || cli["md.document.open"] != "o-md open" {
		t.Fatalf("catalog commands = %v", cli)
	}

	st, root := testStore(t)
	body := "# Plan\n"
	row, err := st.Create("plan", root, &body)
	if err != nil {
		t.Fatal(err)
	}
	sh := newShell(newEnv(st, Config{Cwd: root}), "")
	newDriver(sh, 120, 32).keys("g", "w")
	var exec core.ExecEffect
	for _, ef := range sh.LastEffects {
		if ex, ok := ef.(core.ExecEffect); ok {
			exec = ex
		}
	}
	if want := []string{"--data", st.dataDir(), "open", row.Path}; strings.Join(exec.Args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("g w effects = %+v, want args %v", sh.LastEffects, want)
	}
}
