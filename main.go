// Command o-md is a Markdown document browser, reader and CLI built on
// Ochazuke v2.
package main

import (
	"context"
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

	ochacli "ofam.dev/ochazuke/cli"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/table"
	"ofam.dev/oden"
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	argv, dataFlag, err := splitDataArgs(argv)
	if err != nil {
		fmt.Fprintln(stderr, "o-md:", err)
		return 2
	}
	app := newOdenApp(argv, dataFlag, stdin, stdout, stderr)
	if err := app.Run(context.Background()); err != nil {
		var ee *oden.ExitError
		if errors.As(err, &ee) {
			if ee.Err != nil {
				fmt.Fprintln(stderr, "o-md:", ee.Err)
			}
			return ee.Code
		}
		fmt.Fprintln(stderr, "o-md:", err)
		return 1
	}
	return 0
}

func newOdenApp(argv []string, dataFlag string, stdin io.Reader, stdout, stderr io.Writer) *oden.App {
	makeCLI := func() *cli {
		_, set := loadConfig(configDir())
		st := newStore()
		st.Data = dataDir(dataFlag)
		st.Stdin = stdin
		if roots := set.Strings(rootsSetting, nil); len(roots) > 0 {
			st.Roots = roots
		}
		st.HideArchived = set.Bool("docs.hide-archived", true)
		return &cli{st: st, stdin: stdin, stdout: stdout, browse: systemBrowse, daemonURL: mtmDaemonWebURL, static: !set.Bool(useDaemonSetting, true)}
	}
	wrapSub := func(name string, fn func(c *cli, a []string) error, usage string) func(*oden.Ctx) error {
		return func(oc *oden.Ctx) error {
			c := makeCLI()
			if err := fn(c, oc.Args); err != nil {
				if errors.Is(err, errUsage) {
					fmt.Fprintln(stderr, "usage:", usage)
					return &oden.ExitError{Code: 2}
				}
				return fmt.Errorf("%s: %w", name, err)
			}
			return nil
		}
	}

	info := ochacli.AppInfo{
		Name:     "o-md",
		Version:  Version,
		Summary:  "Markdown document browser, reader, and CLI",
		HelpText: usageText(),
		Modes:    func() []core.Mode { return modes },
		Bindings: func() []core.Binding { return defaultBindings() },
		Specs:    func() []core.CommandSpec { return commandSpecs() },
		RunTUI: func(_ context.Context, rootArgs []string) error {
			if code := interactive(rootArgs, dataFlag, stdin, stdout, stderr); code != 0 {
				return &oden.ExitError{Code: code}
			}
			return nil
		},
		RunSmoke: func(out io.Writer, _ bool) error {
			if code := runSmoke(out, stderr); code != 0 {
				return &oden.ExitError{Code: code, Err: errors.New("smoke failed")}
			}
			return nil
		},
		Manifest: mdExtManifest(),
		Capabilities: &oden.Capabilities{
			Name:         "o-md",
			Version:      Version,
			Summary:      "Markdown document browser, reader, and CLI",
			Capabilities: []string{"query", "catalog", "tui"},
		},
		Query: func(_ context.Context, kind string, qargs []string) (oden.ExtQueryResult, error) {
			if kind != "" && kind != docKind && kind != "document" {
				return oden.ExtQueryResult{}, fmt.Errorf("unknown kind %q (expected %s)", kind, docKind)
			}
			a, err := parseArgs(qargs, "archived")
			if err != nil {
				return oden.ExtQueryResult{}, err
			}
			c := makeCLI()
			qr, err := queryDocs(c.st, strings.Join(a.pos, " "), a.has("archived"))
			if err != nil {
				return oden.ExtQueryResult{}, err
			}
			items := make([]oden.ExtRecord, 0, len(qr.Items))
			for _, it := range qr.Items {
				items = append(items, oden.ExtRecord{
					Kind:            it.Kind,
					ID:              it.ID,
					Fields:          it.Fields,
					ReadOnly:        it.ReadOnly,
					ArchiveStatus:   it.ArchiveStatus,
					StarStatus:      it.StarStatus,
					ChangeSetNumber: it.ChangeSetNumber,
					CreatedAt:       it.CreatedAt,
					UpdatedAt:       it.UpdatedAt,
				})
			}
			return oden.ExtQueryResult{Items: items, Total: qr.Total}, nil
		},
	}

	app := ochacli.NewApp(info, argv, oden.WithStdio(stdin, stdout, stderr))

	app.Add(
		oden.Command{Name: "list", Summary: "list Markdown documents under docs roots", Usage: "[--root DIR] [--archived] [--scratch] [--format table|json|paths]", Handle: wrapSub("list", (*cli).list, subcommands["list"].usage)},
		oden.Command{Name: "show", Aliases: []string{"read"}, Summary: "print a document's Markdown (--json for its record)", Usage: "ID|PATH [--json]", Handle: wrapSub("show", (*cli).show, subcommands["show"].usage)},
		oden.Command{Name: "new", Aliases: []string{"create"}, Summary: "create NAME.md in a docs root", Usage: "[NAME] [--root DIR] [--content TEXT|-]", Handle: wrapSub("new", (*cli).create, subcommands["new"].usage)},
		oden.Command{Name: "rename", Aliases: []string{"move"}, Summary: "rename or move a document without overwriting", Usage: "ID|PATH TO", Handle: wrapSub("rename", (*cli).rename, subcommands["rename"].usage)},
		oden.Command{Name: "archive", Summary: "move a document under ROOT/.archive", Usage: "ID|PATH", Handle: wrapSub("archive", (*cli).archive, subcommands["archive"].usage)},
		oden.Command{Name: "restore", Summary: "restore a document from .archive or system trash", Usage: "ID|PATH", Handle: wrapSub("restore", (*cli).restore, subcommands["restore"].usage)},
		oden.Command{Name: "trash", Summary: "list trashed documents or move one to system trash", Usage: "[list] | ID|PATH", Handle: wrapSub("trash", (*cli).trash, subcommands["trash"].usage)},
		oden.Command{Name: "scratch", Summary: "list scratch buffers, newest first", Usage: "[--json]", Handle: wrapSub("scratch", (*cli).scratch, subcommands["scratch"].usage)},
		oden.Command{Name: "notes", Summary: "list notes on a document", Usage: "FILE [--item MATCH] [--unresolved] [--unsent] [--format jsonl|prompt]", Handle: wrapSub("notes", (*cli).notes, subcommands["notes"].usage)},
		oden.Command{Name: "note", Summary: "add, reply, edit, resolve, or delete a note", Usage: "FILE --item MATCH|--reply ID|--edit ID|--resolve ID|--unresolve ID|--delete ID [--author NAME] [TEXT|-]", Handle: wrapSub("note", (*cli).note, subcommands["note"].usage)},
		oden.Command{Name: "check", Summary: "check a checklist item in a document", Usage: "FILE --item MATCH", Handle: wrapSub("check", (*cli).check, subcommands["check"].usage)},
		oden.Command{Name: "uncheck", Summary: "uncheck a checklist item in a document", Usage: "FILE --item MATCH", Handle: wrapSub("uncheck", (*cli).uncheck, subcommands["uncheck"].usage)},
		oden.Command{Name: "send", Summary: "send a document's notes to a pane", Usage: "FILE --pane ID [--now] [--dry-run]", Handle: wrapSub("send", (*cli).send, subcommands["send"].usage)},
		oden.Command{Name: "render", Summary: "render a document as a standalone HTML page", Usage: "ID|PATH|- [--out FILE] [--title TITLE]", Handle: wrapSub("render", (*cli).render, subcommands["render"].usage)},
		oden.Command{Name: "open", Summary: "render a document and open it in the web viewer", Usage: "ID|PATH|- [--no-render] [--static] [--title TITLE]", Handle: wrapSub("open", (*cli).open, subcommands["open"].usage)},
		oden.Command{
			Name:    "tutorial",
			Summary: "build deterministic tutorial guides and VHS recordings",
			Children: []oden.Command{
				{
					Name:    "build",
					Summary: "run a tutorial spec and emit HTML, VHS tape, SRT, and optional MP4",
					Usage:   "[--spec PATH] [--out DIR] [--vhs]",
					Handle:  func(oc *oden.Ctx) error { return cmdTutorialBuild(oc.Args, stdout, stderr) },
				},
			},
		},
	)

	// Open positional FILE, DIR, or "-" directly in the TUI/reader while keeping
	// oden's "did you mean?" reporting for unknown command words.
	app.Default = func(ctx context.Context, rootArgs []string) error {
		if len(rootArgs) == 0 || rootArgs[0] == stdinWord || strings.HasPrefix(rootArgs[0], "-") {
			return info.RunTUI(ctx, rootArgs)
		}
		arg := rootArgs[0]
		if p, err := expand(arg); err == nil {
			if _, serr := os.Stat(p); serr == nil {
				return info.RunTUI(ctx, rootArgs)
			}
		}
		if strings.HasSuffix(strings.ToLower(arg), ".md") || strings.ContainsRune(arg, os.PathSeparator) {
			return info.RunTUI(ctx, rootArgs)
		}
		return oden.ErrNotFound
	}

	return app
}

func mdExtManifest() *oden.ExtManifest {
	m := manifest()
	schemas := make([]oden.ExtSchema, 0, len(m.Schemas))
	for _, s := range m.Schemas {
		fields := make([]oden.ExtField, 0, len(s.Fields))
		for _, f := range s.Fields {
			fields = append(fields, oden.ExtField{
				Name:        f.Name,
				Type:        string(f.Type),
				Required:    f.Required,
				Description: f.Description,
				Enum:        f.Enum,
				Default:     f.Default,
				RefKinds:    f.RefKinds,
			})
		}
		schemas = append(schemas, oden.ExtSchema{
			Kind:           s.Kind,
			Title:          s.Title,
			Plural:         s.Plural,
			Fields:         fields,
			DefaultColumns: s.DefaultColumns,
			SummaryField:   s.SummaryField,
			UniqueFields:   s.UniqueFields,
		})
	}
	cmds := make([]oden.ExtCommand, 0, len(m.Commands))
	for _, cmd := range m.Commands {
		params := make([]oden.ExtField, 0, len(cmd.Params))
		for _, p := range cmd.Params {
			params = append(params, oden.ExtField{
				Name:        p.Name,
				Type:        string(p.Type),
				Required:    p.Required,
				Description: p.Description,
				Enum:        p.Enum,
				Default:     p.Default,
				RefKinds:    p.RefKinds,
			})
		}
		cmds = append(cmds, oden.ExtCommand{
			ID:          cmd.ID,
			Description: cmd.Description,
			Params:      params,
			Tags:        cmd.Tags,
			Meta:        cmd.Meta,
		})
	}
	return &oden.ExtManifest{
		Name:     m.Name,
		Version:  m.Version,
		Schemas:  schemas,
		Commands: cmds,
	}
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
