// Command o-md is a Markdown document browser, reader and CLI built on
// Ochazuke v2.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/table"
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	argv, dataFlag, err := splitDataArgs(argv)
	if err != nil {
		fmt.Fprintln(stderr, "o-md:", err)
		return 2
	}
	if len(argv) > 0 {
		switch argv[0] {
		case "-h", "--help", "help":
			fmt.Fprintln(stdout, usageText())
			return 0
		case "--version", "-version", "version":
			fmt.Fprintf(stdout, "o-md %s\n", Version)
			return 0
		case "--smoke":
			return runSmoke(stdout, stderr)
		}
		if sub, ok := subcommands[argv[0]]; ok {
			cfg, set := loadConfig(configDir())
			_ = cfg
			st := newStore()
			st.Data = dataDir(dataFlag)
			st.Stdin = stdin
			if roots := set.Strings(rootsSetting, nil); len(roots) > 0 {
				st.Roots = roots
			}
			st.HideArchived = set.Bool("docs.hide-archived", true)
			c := &cli{st: st, stdin: stdin, stdout: stdout}
			if err := sub.run(c, argv[1:]); err != nil {
				if errors.Is(err, errUsage) {
					fmt.Fprintln(stderr, "usage:", sub.usage)
					return 2
				}
				fmt.Fprintf(stderr, "o-md %s: %v\n", argv[0], err)
				return 1
			}
			return 0
		}
	}
	return interactive(argv, dataFlag, stdin, stdout, stderr)
}

func interactive(argv []string, dataFlag string, stdin io.Reader, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv, "r", "smoke", "version", "help", "h")
	if err != nil {
		fmt.Fprintln(stderr, "o-md:", err)
		return 2
	}
	if a.has("help") || a.has("h") {
		fmt.Fprintln(stdout, usageText())
		return 0
	}
	if a.has("version") {
		fmt.Fprintf(stdout, "o-md %s\n", Version)
		return 0
	}
	if a.has("smoke") {
		return runSmoke(stdout, stderr)
	}
	if len(a.pos) > 1 {
		fmt.Fprintf(stderr, "o-md: at most one FILE or DIR (got %d)\n", len(a.pos))
		return 2
	}

	cfg, set := loadConfig(configDir())
	cfg.Cwd, _ = os.Getwd()
	if set.Bool("clipboard", true) {
		cfg.Copy = systemClipboard()
	}

	st := newStore()
	st.Data = dataDir(dataFlag)
	st.Stdin = stdin
	if roots := set.Strings(rootsSetting, nil); len(roots) > 0 {
		st.Roots = roots
	}
	st.HideArchived = set.Bool("docs.hide-archived", true)

	focus := ""
	switch {
	case a.has("r"):
		t, err := st.Reopen()
		if err != nil {
			fmt.Fprintln(stderr, "o-md:", err)
			return 1
		}
		focus = t.Path
		if !isTerminal(stdout) {
			_ = writeJSON(stdout, t.record())
			return 0
		}
	case len(a.pos) == 1:
		arg := a.pos[0]
		if arg == stdinWord {
			t, err := st.Open(stdinWord)
			if err != nil {
				fmt.Fprintln(stderr, "o-md:", err)
				return 1
			}
			focus = t.Path
			if !isTerminal(stdout) {
				_ = writeJSON(stdout, t.record())
				return 0
			}
		} else if p, err := expand(arg); err == nil && isDir(p) {
			st.Roots = []string{p}
			st.Env = func(k string) (string, bool) {
				if k == "O_MD_ROOTS" || k == "MTM_PROJECT_DIRS" {
					return "", false
				}
				return os.LookupEnv(k)
			}
		} else {
			t, err := st.Open(arg)
			if err != nil {
				fmt.Fprintln(stderr, "o-md:", err)
				return 1
			}
			focus = t.Path
			if !isTerminal(stdout) {
				_ = writeJSON(stdout, t.record())
				return 0
			}
		}
	}

	env := newEnv(st, cfg)
	sh := newShell(env, focus)
	if _, err := tea.NewProgram(sh).Run(); err != nil {
		fmt.Fprintln(stderr, "o-md:", err)
		return 1
	}
	return 0
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// configDir is $XDG_CONFIG_HOME/o-md, else ~/.config/o-md.
func configDir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "o-md")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "o-md")
	}
	return ""
}

// loadConfig reads optional bindings.json, themes.json and settings.json
// (JSONC) from dir. Missing files are fine; broken ones are reported as
// notes and skipped. Nothing is ever written.
func loadConfig(dir string) (Config, *config.Settings) {
	var cfg Config
	read := func(name string) []byte {
		if dir == "" {
			return nil
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			cfg.Notes = append(cfg.Notes, name+": "+err.Error())
		}
		return data
	}
	if data := read("bindings.json"); data != nil {
		if bs, err := config.LoadBindings(data); err != nil {
			cfg.Notes = append(cfg.Notes, err.Error())
		} else {
			cfg.Bindings = bs
		}
	}
	if data := read("themes.json"); data != nil {
		if th, err := config.LoadTheme(data, ui.DefaultDarkTheme()); err != nil {
			cfg.Notes = append(cfg.Notes, err.Error())
		} else {
			cfg.Theme = &th
		}
	}
	set, err := config.LoadSettings(read("settings.json"), defaultSettings)
	if err != nil {
		cfg.Notes = append(cfg.Notes, err.Error())
		set, _ = config.LoadSettings(nil, defaultSettings)
	}
	cfg.Settings = set
	return cfg, set
}

// --- smoke ---------------------------------------------------------------------

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;:?]*[A-Za-z]|\x1b\][^\a\x1b]*(\a|\x1b\\)`)

func plain(s string) string { return ansiRe.ReplaceAllString(s, "") }

func maxLineW(s string) int {
	w := 0
	for _, l := range strings.Split(s, "\n") {
		w = max(w, textW(l))
	}
	return w
}

// runSmoke drives a scripted headless 120x32 session over a temporary
// directory through the real keymap, engine, shell and renderer. It never
// touches real user documents or the clipboard.
func runSmoke(stdout, stderr io.Writer) int {
	tmp, err := os.MkdirTemp("", "o-md-smoke-*")
	if err != nil {
		fmt.Fprintln(stderr, "smoke:", err)
		return 1
	}
	defer os.RemoveAll(tmp)

	root := filepath.Join(tmp, "docs")
	sub := filepath.Join(root, "guides")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		fmt.Fprintln(stderr, "smoke:", err)
		return 1
	}
	doc1 := filepath.Join(root, "alpha.md")
	doc2 := filepath.Join(sub, "beta.md")
	doc3 := filepath.Join(root, "gamma.md")
	src1 := strings.Join([]string{
		"# Alpha Architecture",
		"",
		"See [Beta Guide](guides/beta.md) for details.",
		"",
		"- [ ] First open task",
		"  > **owner** 2026-11-20: verify smoke note count",
		"",
		"## Implementation",
		"",
		"```go",
		"fmt.Println(\"hello from alpha\")",
		"```",
		"",
		"## Operations",
		"",
		"Final section.",
	}, "\n") + "\n"
	src2 := "# Beta Guide\n\nSecond document in guides.\n\n## Setup\n\n```sh\necho beta\n```\n"
	src3 := "# Gamma Notes\n\nThird document.\n"
	for path, body := range map[string]string{doc1: src1, doc2: src2, doc3: src3} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			fmt.Fprintln(stderr, "smoke:", err)
			return 1
		}
	}

	st := newStore()
	st.Data = filepath.Join(tmp, "data")
	st.Roots = []string{root}
	st.Env = func(string) (string, bool) { return "", false }
	st.Trash = func(p string) error { return os.Remove(p) }
	st.FromTrash = func(string) string { return "" }

	env := newEnv(st, Config{Cwd: root})
	sh := newShell(env, "")
	d := newDriver(sh, 120, 32)
	app := func() App { return appOf(sh.State) }
	frame := func() string { return plain(sh.View().Content) }

	var results []string
	fails := 0
	check := func(name string, ok bool) {
		mark := "ok  "
		if !ok {
			mark, fails = "FAIL", fails+1
		}
		results = append(results, mark+" "+name)
	}

	f := frame()
	check("frame is 120x32", len(strings.Split(f, "\n")) == 32 && maxLineW(f) <= 120)
	check("lists all 3 temp docs", len(app().Docs) == 3 && strings.Contains(f, " LIST "))

	// Filter with / and readline backspace, then esc clears.
	d.keys("/")
	d.typeText("Alpha")
	check("/ filters while typing", app().Typing && app().filteredCount() == 1)
	d.keys("esc")
	check("esc clears filter", !app().Typing && app().Query == "" && app().filteredCount() == 3)

	// Sort by title ascending so Alpha Architecture is row 0.
	d.keys("s")
	check("s sorts by title", app().List.SortField == cellTitle && app().List.SortDir == table.SortAsc)
	d.keys("g", "g")
	check("reader loads focused doc", app().ReaderPath == doc1 && len(app().Reader.Headings) == 3)

	// Heading nav, TOC toggle, code yank.
	d.keys("t")
	check("t toggles TOC", app().Reader.ShowTOC && strings.Contains(frame(), "Contents"))
	d.keys("]")
	check("] jumps to next heading", app().Reader.Offset > 0)
	d.keys("[")
	check("[ returns to first heading", app().Reader.Offset == 0)
	d.keys("y")
	check("y yanks code block", strings.Contains(app().Register, "hello from alpha"))

	// Focus reader and follow Markdown link to Beta Guide.
	d.keys("enter")
	check("enter focuses reader", app().Focus == nodeReader && strings.Contains(frame(), " READ "))
	d.keys("enter")
	check("enter on link opens Beta Guide", app().ReaderPath == doc2)
	d.keys("esc")
	check("esc returns focus to list", app().Focus == nodeList)

	// Group by folder and collapse.
	d.keys("g", "b")
	check("g b groups by folder", app().List.GroupField == cellFolder)
	d.keys("g", "b", "g", "b")
	check("g b cycles back to ungrouped", app().List.GroupField == "")

	// Palette & help.
	d.keys(":")
	check(": opens palette", len(sh.State.Modals) == 1 && sh.State.Modals[0].ID == modalPalette)
	d.keys("esc", "?")
	check("? opens live help", len(sh.State.Modals) == 1 && strings.Contains(frame(), "filter.open"))
	d.keys("esc")

	// Catalog & query wire protocol check.
	catBytes, err := json.Marshal(manifest())
	check("catalog marshals cleanly", err == nil && strings.Contains(string(catBytes), docKind))
	qr, err := queryDocs(st, "beta", false)
	check("query returns matching record", err == nil && qr.Total == 1 && qr.Items[0].Kind == docKind)

	f = frame()
	for _, line := range strings.Split(f, "\n") {
		fmt.Fprintln(stdout, strings.TrimRight(line, " "))
	}
	fmt.Fprintln(stdout)
	for _, r := range results {
		fmt.Fprintln(stdout, r)
	}
	fmt.Fprintf(stdout, "smoke: %d/%d checks passed · %d docs · %d renders\n", len(results)-fails, len(results), len(app().Docs), sh.Renders)
	if fails > 0 {
		return 1
	}
	return 0
}
