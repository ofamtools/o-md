package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ofam.dev/o-md/subsystems/catalog"
	"ofam.dev/o-md/subsystems/values"
	"ofam.dev/o-md/subsystems/workspace"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	otea "ofam.dev/ochazuke/tea"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/markdown"
	"ofam.dev/ochazuke/widgets/pathpicker"
	"ofam.dev/ochazuke/widgets/picker"
	"ofam.dev/ochazuke/widgets/table"
)

// Frame and node IDs.
const (
	pageID       = "main"
	nodeList     = "list"
	nodeReader   = "reader"
	nodeFilter   = "filter"
	modalPalette = "palette"
	modalFiles   = "files"
	modalHelp    = "help"
	modalForm    = "form"
	modalChoose  = "choose"
)

// Row cell keys. Every key is filtered; only the columns are drawn.
const (
	cellTitle    = "title"
	cellFolder   = "folder"
	cellModified = "modified"
	cellTasks    = "tasks"
	cellNotes    = "notes"
	cellRoot     = "root"
	cellPath     = "path"
)

// sortKeys are what s cycles through ("" is newest first, the store order).
var sortKeys = catalogValue[[]string]("sort")

// groupKeys are what g b cycles through.
var groupKeys = catalogValue[[]string]("group")

var cellNames = catalogValue[map[string]string]("cell-names")

// App is the page state, kept by value in the page frame's Data. Handlers
// copy it, change the copy and store it back.
type App struct {
	Coverage values.Coverage
	Pair     workspace.LocationPair
	Docs     []docRow
	Extra    []string // files opened by path that lie under no root, kept listed
	base     []table.Row
	List     table.Model

	Query     string
	QueryLine input.Line
	Match     table.MatchMode
	FilterErr string
	Typing    bool

	NS           string // only documents under this root ("" = all)
	ShowArchived bool

	Reader     markdown.Model
	ReaderPath string

	Focus string // nodeList or nodeReader
	Ratio float64

	Status, Tone string
	Register     string
	Confirm      string
	prevConfirm  string

	RootsDeferred bool
	Hydrated      map[string]bool
	StoredProps   map[string]map[string]any
}

func (a App) clone() App {
	a.List = a.List.Copy()
	a.QueryLine.Text = slices.Clone(a.QueryLine.Text)
	return a
}

func appOf(s core.State) App {
	a, _ := s.Pages[pageID].Data.(App)
	return a
}

func withApp(s core.State, a App) core.State {
	f := s.Pages[pageID]
	f.Data = a
	f.FocusID = a.Focus
	if a.Typing {
		f.FocusID = nodeFilter
	}
	s.Pages = maps.Clone(s.Pages)
	s.Pages[pageID] = f
	return s
}

func (a *App) note(msg string) { a.Status, a.Tone = msg, "success" }
func (a *App) info(msg string) { a.Status, a.Tone = msg, "info" }
func (a *App) warn(msg string) { a.Status, a.Tone = msg, "warning" }
func (a *App) fail(msg string) { a.Status, a.Tone = msg, "error" }

// --- environment ------------------------------------------------------------

// Env is the immutable session configuration shared by handlers and the view.
type Env struct {
	Catalog           *catalog.Catalog
	Trail             string
	PropertyLayout    string
	St                *Store
	Km                *core.Keymap
	Bindings          []core.Binding
	Specs             []core.CommandSpec
	Theme             ui.Theme
	Copy              func(string) error // nil: yanks stay in the register only
	FS                pathpicker.FS
	Cwd               string
	Getenv            func(string) string
	Self              string // this program, run for verbs that leave the TUI (doc.web)
	Match             table.MatchMode
	Ratio             float64
	StackW            int
	LazyScan          bool
	BackgroundHydrate bool
	Notes             []string
}

// Config is what main (or a test) supplies to build an Env.
type Config struct {
	Catalog  *catalog.Catalog
	Bindings []core.Binding
	Theme    *ui.Theme
	Settings *config.Settings
	Copy     func(string) error
	FS       pathpicker.FS
	Cwd      string
	Getenv   func(string) string
	Notes    []string
}

var defaultSettings = catalogValue[map[string]any]("settings")

var modes = catalogValue[[]core.Mode]("modes")

func newEnv(st *Store, cfg Config) *Env {
	env := &Env{St: st, Theme: ui.DefaultDarkTheme(), Copy: cfg.Copy, FS: cfg.FS, Cwd: cfg.Cwd, Getenv: cfg.Getenv, Notes: cfg.Notes}
	if cfg.Theme != nil {
		env.Theme = *cfg.Theme
	}
	if env.FS == nil {
		env.FS = mdFS{pathpicker.OSFS{}}
	}
	if env.Getenv == nil {
		env.Getenv = os.Getenv
	}
	env.Catalog = cfg.Catalog
	if env.Catalog == nil {
		env.Catalog = vocabulary
	}
	env.Self = "o-md"
	if self, err := os.Executable(); err == nil {
		env.Self = self
	}
	set := cfg.Settings
	if set == nil {
		set, _ = config.LoadSettings(nil, defaultSettings)
	}
	switch m := table.MatchMode(set.String("matchMode", "substring")); m {
	case table.MatchSubstring, table.MatchFuzzy, table.MatchRegex:
		env.Match = m
	default:
		env.Match = table.MatchSubstring
		env.Notes = append(env.Notes, "settings: matchMode must be substring, fuzzy or regex")
	}
	env.Ratio = min(max(set.Float("listRatio", 0.45), 0.2), 0.8)
	env.StackW = set.Int("stackWidth", 100)
	env.LazyScan = set.Bool("docs.lazy-scan", true)
	env.Specs = catalogEntry[[]core.CommandSpec](env.Catalog, "commands")
	modes := catalogEntry[[]core.Mode](env.Catalog, "modes")
	env.Trail = set.String("trail.placement", "header")
	env.PropertyLayout = set.String("properties.layout", "form")
	for _, d := range config.CheckBindings(modes, cfg.Bindings, env.Specs...) {
		if d.Severity == config.SevError {
			env.Notes = append(env.Notes, fmt.Sprintf("bindings.json #%d: %s", d.Index, d.Message))
		}
	}
	env.Bindings = config.MergeBindings(catalogEntry[[]core.Binding](env.Catalog, "bindings"), cfg.Bindings)
	km, err := core.NewKeymap(modes, env.Bindings, env.Specs...)
	if err != nil && len(env.Notes) == 0 {
		env.Notes = append(env.Notes, "bindings: "+strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	env.Km = km
	return env
}

// mdFS shows directories and Markdown files only.
type mdFS struct{ pathpicker.FS }

func (f mdFS) ReadDir(dir string) ([]pathpicker.DirEntry, error) {
	es, err := f.FS.ReadDir(dir)
	var out []pathpicker.DirEntry
	for _, e := range es {
		if e.IsDir || isMarkdown(e.Name) {
			out = append(out, e)
		}
	}
	return out, err
}

func isMarkdown(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return true
	}
	return false
}

// --- commands and bindings ------------------------------------------------------

func commandSpecs() []core.CommandSpec { return catalogValue[[]core.CommandSpec]("commands") }

func defaultBindings() []core.Binding { return catalogValue[[]core.Binding]("bindings") }

// --- engine -----------------------------------------------------------------------

type fn func(s core.State, a *App, c core.Command) (core.State, []core.Effect)

// wrap turns an app handler into a core.Handler: it copies the App, clears
// the last status and any pending confirmation, sizes the list and reader,
// runs fn, keeps the reader on the focused document and stores the App back.
func (env *Env) wrap(f fn) core.Handler {
	return func(s core.State, c core.Command) core.StepResult {
		a := appOf(s).clone()
		a.prevConfirm, a.Confirm = a.Confirm, ""
		a.Status, a.Tone = "", ""
		env.size(&a, s)
		s, effects := f(s, &a, c)
		a.prevConfirm = ""
		env.size(&a, s)
		env.hydrateVisible(&a)
		env.syncReader(&a)
		env.size(&a, s)
		return core.Next(withApp(s, a), effects...)
	}
}

// size gives the list and the reader their page sizes from the layout.
func (env *Env) size(a *App, s core.State) {
	g := env.geometry(a, s.Width, s.Height)
	a.List.PageSize = g.listRows
	a.Reader.PageSize = g.readerRows
}

// syncReader loads the focused document into the reader when it changed.
func (env *Env) syncReader(a *App) {
	row, ok := a.focusedDoc()
	if !ok {
		if a.ReaderPath != "" || a.Reader.Title == "" {
			a.ReaderPath = ""
			a.Reader = *markdown.New("Reader", "*No document selected.*")
		}
		return
	}
	a.Pair.Reveal(row.Path)
	a.Pair.FocusSurface(a.Focus)
	if a.Pair.Location() == a.ReaderPath {
		return
	}
	env.loadReader(a, row)
}

func (env *Env) loadReader(a *App, row docRow) {
	src, err := env.St.readDoc(row.Path)
	if err != nil {
		src = "**Cannot read** `" + row.Path + "`: " + err.Error()
	} else if sum, rerr := env.St.recordContent(row.Path, src); rerr == nil {
		if !a.Hydrated[row.Path] {
			applyHydratedSummaries(a, map[string]docSummary{row.Path: sum})
			if updated, ok := a.focusedDoc(); ok && updated.Path == row.Path {
				row = updated
			}
		}
	}
	a.setReader(row, src)
}

func (a *App) setReader(row docRow, src string) {
	ps := a.Reader.PageSize
	toc := a.Reader.ShowTOC
	a.Reader = *markdown.New(row.Title, src)
	a.Reader.PageSize, a.Reader.ShowTOC = ps, toc
	a.ReaderPath = row.Path
}

// reloadReader reads the reader's document again, keeping its position.
func (env *Env) reloadReader(a *App) {
	if a.ReaderPath == "" {
		return
	}
	src, err := env.St.readDoc(a.ReaderPath)
	if err != nil {
		return
	}
	_, _ = env.St.recordContent(a.ReaderPath, src)
	a.Reader.SetSource(src)
}

func setMode(s core.State, mode string) core.State {
	f := s.Pages[pageID]
	f.Mode = mode
	s.Pages = maps.Clone(s.Pages)
	s.Pages[pageID] = f
	return s
}

func openModal(s core.State, id, mode string, data any) core.State {
	s = closeModal(s, id)
	s.Modals = append(slices.Clone(s.Modals), core.Frame{ID: id, Kind: core.FrameModal, Mode: mode, FocusID: id, Data: data})
	return s
}

func closeModal(s core.State, id string) core.State {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		s.Modals = slices.Delete(slices.Clone(s.Modals), i, i+1)
	}
	return s
}

func modalData(s core.State, id string) any {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		return s.Modals[i].Data
	}
	return nil
}

func setModalData(s core.State, id string, data any) core.State {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		s.Modals = slices.Clone(s.Modals)
		s.Modals[i].Data = data
	}
	return s
}

// dispatch asks the shell to run cmd through the engine after this step
// (palette picks), so it meets the same handlers and guards as a key.
func dispatch(c core.Command) core.Effect { return core.CustomEffect{Kind: "dispatch", Data: c} }

// motions are the standard motions the list and the reader handle.
var motions = []string{"motion.down", "motion.up", "motion.top", "motion.bottom", "motion.page.down", "motion.page.up", "motion.half.down", "motion.half.up", "motion.block.next", "motion.block.prev"}

func newEngine(env *Env) *core.Engine {
	e := core.NewEngine(env.Km)
	h := func(id string, f fn) { e.Handle(id, env.wrap(f)) }
	scoped := func(scope, id string, f fn) { e.HandleScope(scope, id, env.wrap(f)) }

	for _, id := range motions {
		scoped("list", id, env.listMotion)
		scoped("markdown", id, env.readerCmd)
		scoped("palette", id, env.pickCmd(modalPalette))
		scoped("choose", id, env.pickCmd(modalChoose))
		scoped("files", id, env.filesCmd)
		scoped("help", id, env.helpScroll)
		scoped("form", id, env.formCmd)
	}
	for _, sp := range markdown.Specs() {
		h(sp.ID, env.readerCmd)
	}
	h("heading.next", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		c.ID = "motion.block.next"
		return env.readerCmd(s, a, c)
	})
	h("heading.prev", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		c.ID = "motion.block.prev"
		return env.readerCmd(s, a, c)
	})

	h("filter.open", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		effects := env.ensureRoots(a)
		if len(effects) == 0 && env.BackgroundHydrate {
			effects = env.scheduleHydrate(a)
		}
		a.Typing, a.Focus = true, nodeList
		return setMode(s, "input"), effects
	})
	h("filter.mode.cycle", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		m := table.Model{MatchMode: a.Match}
		m.CycleMatchMode()
		a.Match = m.MatchMode
		a.reproject()
		a.info("match mode: " + string(a.Match))
		return s, nil
	})
	h("filter.clear", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		if a.Query == "" {
			return s, nil
		}
		a.Query = ""
		a.reproject()
		a.info("filter cleared")
		return s, nil
	})
	lineEdit := func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		a.QueryLine.Sync(a.Query)
		var changed bool
		switch c.ID {
		case "input.insert":
			changed = a.QueryLine.Insert(c.Arg("text"))
		default:
			changed, _ = a.QueryLine.HandleCommand(c)
		}
		if changed {
			a.Query = a.QueryLine.Value()
			a.reproject()
		}
		return s, nil
	}
	h("input.insert", lineEdit)
	for _, id := range input.ReadlineCommandIDs() {
		h(id, lineEdit)
	}
	h("input.accept", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		a.Typing = false
		return setMode(s, "normal"), nil
	})
	h("input.cancel", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		a.Typing, a.Query = false, ""
		a.reproject()
		return setMode(s, "normal"), nil
	})

	h("sort.cycle", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		effects := env.ensureRoots(a)
		i := (slices.Index(sortKeys, a.List.SortField) + 1) % len(sortKeys)
		a.List.SortField = sortKeys[i]
		a.List.SortDir = table.SortAsc
		if a.List.SortField == "" {
			a.List.SortDir = table.SortNone
		}
		a.reproject()
		a.info(sortLabel(a))
		if len(effects) == 0 && env.BackgroundHydrate && (a.List.SortField == cellTitle || a.List.SortField == cellTasks || a.List.SortField == cellNotes) {
			effects = env.scheduleHydrate(a)
		}
		return s, effects
	})
	h("sort.reverse", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		effects := env.ensureRoots(a)
		if a.List.SortField == "" {
			a.List.SortField, a.List.SortDir = cellModified, table.SortAsc // oldest first
		} else if a.List.SortDir == table.SortAsc {
			a.List.SortDir = table.SortDesc
		} else {
			a.List.SortDir = table.SortAsc
		}
		a.reproject()
		a.info(sortLabel(a))
		if len(effects) == 0 && env.BackgroundHydrate && (a.List.SortField == cellTitle || a.List.SortField == cellTasks || a.List.SortField == cellNotes) {
			effects = env.scheduleHydrate(a)
		}
		return s, effects
	})
	h("group.cycle", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		effects := env.ensureRoots(a)
		keep, onRow := a.focusedID()
		a.List.GroupField = groupKeys[(slices.Index(groupKeys, a.List.GroupField)+1)%len(groupKeys)]
		a.List.Collapsed = nil
		if a.List.GroupField == "" {
			a.info("not grouped")
		} else {
			a.info("grouped by " + cellNames[a.List.GroupField])
		}
		if !onRow || !a.focusRow(keep) {
			a.List.SelectedIdx = 0
		}
		a.List.Focused()
		return s, effects
	})
	h("group.collapse", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		if a.List.GroupField == "" {
			a.warn("not grouped — g b groups the list")
			return s, nil
		}
		a.List.ToggleGroup()
		return s, nil
	})
	h("namespace.pick", env.namespacePick)
	h("archived.toggle", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		a.ShowArchived = !a.ShowArchived
		a.RootsDeferred = false
		env.reload(a, "")
		if a.ShowArchived {
			a.info("showing archived documents")
		} else {
			a.info("archived documents hidden")
		}
		if env.BackgroundHydrate {
			return s, env.scheduleHydrate(a)
		}
		return s, nil
	})
	h("list.reload", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		a.RootsDeferred = false
		env.reload(a, "")
		env.reloadReader(a)
		a.note(fmt.Sprintf("%d documents", len(a.Docs)))
		if env.BackgroundHydrate {
			return s, env.scheduleHydrate(a)
		}
		return s, nil
	})
	h("index.hydrate", env.applyHydrateBatch)
	h("focus.toggle", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		if a.Focus == nodeReader {
			a.Focus = nodeList
			return s, env.ensureRoots(a)
		}
		a.Focus = nodeReader
		return s, nil
	})
	h("focus.reader", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		if _, ok := a.focusedDoc(); !ok {
			a.warn("no document under the cursor")
			return s, nil
		}
		a.Focus = nodeReader
		return s, nil
	})
	h("focus.list", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		a.Focus = nodeList
		return s, env.ensureRoots(a)
	})
	h("yank.code", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		c.ID = markdown.CmdCodeYank
		return env.readerCmd(s, a, c)
	})
	h("yank.path", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		row, ok := a.focusedDoc()
		if !ok {
			a.warn("no document under the cursor")
			return s, nil
		}
		return s, env.yank(a, row.Path, "path")
	})
	h("clipboard.done", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		if err, _ := c.Args["error"].(error); err != nil {
			a.warn("clipboard: " + err.Error() + " (kept in the register)")
		} else {
			a.note("copied to the clipboard")
		}
		return s, nil
	})

	h("property.open", env.propertyOpen)
	h("settings.open", env.settingsOpen)
	h("relation.list", env.relationList)
	h("relation.remove", env.relationRemove)
	h("relation.put", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		return env.relationForm(s, a, ""), nil
	})
	h("doc.new", env.docForm("new"))
	h("doc.rename", env.docForm("rename"))
	h("doc.move", env.docForm("move"))
	for _, id := range append([]string{form.CmdInsert, form.CmdBackspace, "form.clear", form.CmdSubmit, form.CmdCancel, form.CmdToggle, form.CmdPick}, input.ReadlineCommandIDs()...) {
		scoped("form", id, env.formCmd)
	}
	h("doc.archive", env.archive)
	h("doc.trash", env.trash)
	h("doc.restore", env.restorePick)
	h("doc.edit", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		row, ok := a.focusedDoc()
		if !ok {
			a.warn("no document under the cursor")
			return s, nil
		}
		argv, err := editorCommand(env.Getenv, row.Path)
		if err != nil {
			a.fail(err.Error())
			return s, nil
		}
		a.info("editing " + filepath.Base(row.Path))
		return s, []core.Effect{core.ExecEffect{Name: argv[0], Args: argv[1:], Dir: filepath.Dir(row.Path), Slot: "editor", Command: "editor.done"}}
	})
	h("editor.done", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		env.reload(a, "")
		env.reloadReader(a)
		if err, _ := c.Args["error"].(error); err != nil {
			a.warn("editor: " + err.Error())
		} else {
			a.note("back from the editor; reloaded")
		}
		return s, nil
	})

	// doc.web runs this program's own `open` verb, so the TUI and the CLI
	// share one path to the web viewer.
	h("doc.web", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		row, ok := a.focusedDoc()
		if !ok {
			a.warn("no document under the cursor")
			return s, nil
		}
		a.info("opening " + filepath.Base(row.Path) + " in the web viewer")
		return s, []core.Effect{core.ExecEffect{Name: env.Self, Args: []string{"--data", env.St.dataDir(), "open", row.Path}, Slot: "viewer", Command: "viewer.done"}}
	})
	h("viewer.done", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		if err, _ := c.Args["error"].(error); err != nil {
			a.warn("web viewer: " + err.Error())
		}
		return s, nil
	})

	h("palette.open", env.paletteOpen)
	for _, id := range append([]string{"palette.insert", "palette.backspace", "palette.close", picker.CmdConfirm, picker.CmdModeCycle}, input.ReadlineCommandIDs()...) {
		scoped("palette", id, env.pickCmd(modalPalette))
	}
	for _, id := range append([]string{"choose.insert", "choose.backspace", "choose.close", picker.CmdConfirm, picker.CmdModeCycle}, input.ReadlineCommandIDs()...) {
		scoped("choose", id, env.pickCmd(modalChoose))
	}
	h("file.open", env.filesOpen)
	for _, id := range append([]string{"files.insert", "files.backspace", "files.close", pathpicker.CmdOpen, pathpicker.CmdParent, pathpicker.CmdHiddenToggle, pathpicker.CmdPreviewToggle, pathpicker.CmdModeCycle, picker.CmdConfirm}, input.ReadlineCommandIDs()...) {
		scoped("files", id, env.filesCmd)
	}
	h("help.open", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		return openModal(s, modalHelp, "help", 0), nil
	})
	h("help.close", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		return closeModal(s, modalHelp), nil
	})
	h("app.close", func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		return s, []core.Effect{core.QuitEffect{}}
	})
	return e
}

func sortLabel(a *App) string {
	if a.List.SortField == "" || a.List.SortDir == table.SortNone {
		return "newest first"
	}
	dir := "ascending"
	if a.List.SortDir == table.SortDesc {
		dir = "descending"
	}
	return "sorted by " + cellNames[a.List.SortField] + " " + dir
}

func (env *Env) listMotion(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	if (c.ID == "motion.bottom" || c.ID == "motion.top") && c.Count > 0 {
		a.List.SelectedIdx = c.Count - 1
		a.List.Focused()
		return s, nil
	}
	a.List.HandleCommand(c)
	return s, nil
}

// readerCmd runs a motion or a markdown command on the reader. An open
// action on a Markdown link reads the linked document; other links and
// yanks are reported (yanks also copied).
func (env *Env) readerCmd(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	if a.ReaderPath == "" {
		a.warn("no document in the reader")
		return s, nil
	}
	act, _ := a.Reader.HandleCommand(c)
	switch act.Kind {
	case markdown.ActionYank:
		return s, env.yank(a, act.Text, "code block")
	case markdown.ActionOpen:
		env.followLink(a, act.Target)
	default:
		switch c.ID {
		case markdown.CmdCodeYank:
			a.info("no code block in this document")
		case markdown.CmdLinkOpen, markdown.CmdLinkNext, markdown.CmdLinkPrev:
			if len(a.Reader.Links) == 0 {
				a.info("no links in this document")
			}
		case markdown.CmdTOCToggle:
			if a.Reader.ShowTOC {
				a.info("contents shown · ctrl+n/ctrl+p select · g o jumps (reader focused) · alt+j/k headings")
			}
		}
	}
	return s, nil
}

// followLink reads a relative or file Markdown link in the reader; other
// targets are only reported (and copied to the register).
func (env *Env) followLink(a *App, target string) {
	t, _, _ := strings.Cut(target, "#")
	t = strings.TrimPrefix(t, "file://")
	if t == "" {
		a.info("link to a section of this document: " + target)
		return
	}
	if strings.Contains(t, "://") || strings.HasPrefix(t, "mailto:") || !isMarkdown(t) {
		a.Register = target
		a.info("link " + target + " (in the register; o-md opens Markdown links only)")
		return
	}
	path := t
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(a.ReaderPath), path)
	}
	path = filepath.Clean(path)
	if !exists(path) {
		a.warn("no such file: " + tilde(path))
		return
	}
	env.openPath(a, path)
	a.Focus = nodeReader
	a.note("opened " + filepath.Base(path))
}

// openPath focuses the document at path, listing it when it lies under no
// root (or is hidden by the filter or the root filter: those are cleared).
func (env *Env) openPath(a *App, path string) {
	if !slices.ContainsFunc(a.Docs, func(r docRow) bool { return r.Path == path }) {
		if !slices.Contains(a.Extra, path) {
			a.Extra = append(slices.Clone(a.Extra), path)
		}
		env.reload(a, "")
	}
	id := a.idOf(path)
	if !a.focusRow(id) {
		a.Query, a.NS = "", ""
		a.reproject()
		a.focusRow(id)
	}
	env.syncReader(a)
}

func (env *Env) yank(a *App, text, what string) []core.Effect {
	a.Register = text
	if env.Copy == nil {
		a.info("yanked " + what + " to the register (no clipboard tool)")
		return nil
	}
	a.info("yanked " + what)
	cp := env.Copy
	return []core.Effect{core.AsyncEffect{Slot: "clipboard", Command: "clipboard.done", Run: func(context.Context) (any, error) {
		return nil, cp(text)
	}}}
}

// --- shell ---------------------------------------------------------------------------

// newShell builds the engine and tea shell; focus, when set, is a path to
// open in the reader at start.
func newShell(env *Env, focus string) *otea.Shell {
	a := App{Match: env.Match, Ratio: env.Ratio, Focus: nodeList, Pair: workspace.NewLocationPair("", nodeList)}
	a.List = *table.New(listColumns(), nil)
	a.List.MatchMode = env.Match
	if focus != "" && env.LazyScan && exists(focus) && env.loadSingleFile(&a, focus) {
		a.Focus = nodeReader
		a.RootsDeferred = true
	} else {
		env.reload(&a, "")
		if focus != "" {
			env.openPath(&a, focus)
			a.Focus = nodeReader
		}
	}
	env.syncReader(&a)
	if len(env.Notes) > 0 {
		a.warn(strings.Join(env.Notes, " · "))
	}
	initial := withApp(core.NewState(core.Frame{ID: pageID, Mode: "normal"}), a)
	sh := otea.New(newEngine(env), initial, env.view, env.Theme)
	sh.Renderer = ui.NewRenderer(ui.DefaultCacheEntries)
	sh.Renderer.Trail.Placement = env.Trail
	sh.OnPassThrough = func(e core.PassToWidgetEffect) tea.Cmd {
		if e.Mouse == nil {
			return nil
		}
		id := map[string]string{"wheeldown": "motion.down", "wheelup": "motion.up"}[e.Mouse.Button]
		if id == "" {
			return nil
		}
		return func() tea.Msg { return core.CommandEvent{Command: core.Command{ID: id, Count: 3, Source: "mouse"}} }
	}
	sh.OnCustom = func(e core.CustomEffect) tea.Cmd {
		c, ok := e.Data.(core.Command)
		if e.Kind != "dispatch" || !ok {
			return nil
		}
		return func() tea.Msg { return core.CommandEvent{Command: c} }
	}
	return sh
}

// driver feeds a Shell synchronously, without a terminal: every command a
// step returns runs at once and its message is fed back. The smoke run and
// the tests use it.
type driver struct{ sh *otea.Shell }

func newDriver(sh *otea.Shell, w, h int) *driver {
	sh.Engine.PrefixTimeout = 0
	sh.MaxFPS = 0
	d := &driver{sh: sh}
	d.send(tea.WindowSizeMsg{Width: w, Height: h})
	return d
}

func (d *driver) send(msg tea.Msg) {
	_, cmd := d.sh.Update(msg)
	d.pump(cmd)
}

func (d *driver) pump(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var m tea.Msg
	select {
	case m = <-done:
	case <-time.After(5 * time.Second):
		return
	}
	switch m := m.(type) {
	case tea.BatchMsg:
		for _, c := range m {
			d.pump(c)
		}
	case tea.QuitMsg, nil:
	default:
		d.send(m)
	}
}

func (d *driver) keys(names ...string) {
	for _, n := range names {
		d.send(keyMsg(n))
	}
}

func (d *driver) typeText(s string) {
	for _, r := range s {
		if r == ' ' {
			d.send(keyMsg("space"))
		} else {
			d.send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
}

func keyMsg(n string) tea.KeyPressMsg {
	var mod tea.KeyMod
	for {
		if rest, ok := strings.CutPrefix(n, "ctrl+"); ok && len(rest) > 0 {
			mod, n = mod|tea.ModCtrl, rest
		} else if rest, ok := strings.CutPrefix(n, "alt+"); ok && len(rest) > 0 {
			mod, n = mod|tea.ModAlt, rest
		} else if rest, ok := strings.CutPrefix(n, "shift+"); ok && len(rest) > 0 {
			mod, n = mod|tea.ModShift, rest
		} else {
			break
		}
	}
	if r, ok := namedKeys[n]; ok {
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}
	if n == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " ", Mod: mod}
	}
	r := []rune(n)[0]
	if mod != 0 {
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}
	return tea.KeyPressMsg{Code: r, Text: n}
}
