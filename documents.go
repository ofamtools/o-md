package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"ofam.dev/o-md/subsystems/rendering"
	"ofam.dev/o-md/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/pathpicker"
	"ofam.dev/ochazuke/widgets/picker"
	"ofam.dev/ochazuke/widgets/table"
)

// The document list and the actions on documents: every change goes
// through the Store, then the list is walked again so it shows the disk.

func listColumns() []table.Column { return catalogValue[[]table.Column]("columns") }

func buildTableRow(r docRow, props map[string]any, fields []core.ParamSpec) table.Row {
	mod := shortTime(r.Modified)
	if r.Archived {
		mod = "▣ " + mod
	}
	cells := rendering.Cells(fields, props)
	cells[cellTitle] = r.Title
	cells[cellFolder] = r.Folder
	cells[cellModified] = mod
	cells[cellTasks] = blankZero(r.OpenTasks)
	cells[cellNotes] = blankZero(r.OpenNotes)
	cells[cellRoot] = tilde(r.Root)
	cells[cellPath] = tilde(r.Path)
	return table.Row{ID: r.ID, Ref: &core.Ref{Kind: docKind, ID: r.ID}, Cells: cells}
}

// loadSingleFile opens one explicit target file directly into the reader and
// list with a single file read and zero base-directory scanning.
func (env *Env) loadSingleFile(a *App, path string) bool {
	src, err := env.St.readDoc(path)
	if err != nil {
		return false
	}
	if _, err := env.St.recordContent(path, src); err != nil {
		return false
	}
	row, _, err := env.St.statRow(env.St.rootOf(path), path)
	if err != nil {
		return false
	}
	stored, err := env.St.state.backend().Open(path)
	if err != nil {
		return false
	}
	props := rowProperties(row)
	storedProps := stored.Properties()
	for k, v := range storedProps {
		if v != nil {
			props[k] = v
		}
	}
	rec := values.NewRecord(stored.Kind(), stored.ID(), props)
	row = rowFromRecord(row, rec)

	allRels, relErr := env.St.Relations(nil)
	if relErr != nil {
		a.warn(relErr.Error())
	}
	relIdx := newRelationIndex(allRels)
	fields := docFields()
	propValues := defaultsForPropertiesWith(props, propertyDefaults(), propertyDefaultSources())
	propValues["id"] = row.ID
	propValues["relations"] = relIdx.matching(row.ID, row.Path)

	a.Coverage = values.NewCoverage(1, 0, 1, true)
	a.Extra = []string{path}
	a.Docs = []docRow{row}
	a.Hydrated = map[string]bool{path: true}
	a.StoredProps = map[string]map[string]any{row.ID: storedProps, row.Path: storedProps}
	a.base = []table.Row{buildTableRow(row, propValues, fields)}
	a.List.Columns = propertyColumns(a.base)
	a.reproject()
	a.focusRow(row.ID)
	a.setReader(row, src)
	a.Pair.Reveal(row.Path)
	a.Pair.FocusSurface(nodeReader)
	return true
}

// reload walks the roots again (or only Extra when base-dir scanning is
// deferred) and keeps the cursor on focusPath when given, else on the focused
// document.
func (env *Env) reload(a *App, focusPath string) {
	keep := focusPath
	if keep == "" {
		if row, ok := a.focusedDoc(); ok {
			keep = row.Path
		}
	}
	fields := docFields()
	defaults := propertyDefaults()
	sources := propertyDefaultSources()
	allRels, relErr := env.St.Relations(nil)
	if relErr != nil {
		a.warn(relErr.Error())
	}
	relIdx := newRelationIndex(allRels)
	overrides := env.St.storedOverrides()

	var rows []docRow
	var baseRows []table.Row
	hydrated := map[string]bool{}

	if !a.RootsDeferred {
		page, h, err := env.St.pageIndexed("", false, a.ShowArchived || !env.St.HideArchived, nil)
		a.Coverage = page.Coverage()
		hydrated = h
		if err != nil {
			a.fail("listing: " + err.Error())
		}
		records := page.Records()
		rows = make([]docRow, 0, len(records)+len(a.Extra))
		baseRows = make([]table.Row, 0, len(records)+len(a.Extra))
		for _, rec := range records {
			r := rowFromRecord(docRow{}, rec)
			rows = append(rows, r)
			props := defaultsForPropertiesWith(rec.Properties(), defaults, sources)
			props["id"] = r.ID
			props["relations"] = relIdx.matching(r.ID, r.Path)
			baseRows = append(baseRows, buildTableRow(r, props, fields))
		}
	}

	extra := a.Extra[:0:0]
	for _, p := range a.Extra {
		if !exists(p) || slices.ContainsFunc(rows, func(r docRow) bool { return r.Path == p }) {
			continue
		}
		var row docRow
		var isHydrated bool
		var err error
		if a.RootsDeferred || !env.LazyScan {
			row, err = env.St.Row(p)
			isHydrated = err == nil
		} else {
			row, isHydrated, err = env.St.statRow(env.St.rootOf(p), p)
			if err == nil {
				if rec, oerr := env.St.state.backend().Open(p); oerr == nil {
					row = rowFromRecord(row, rec)
				}
			}
		}
		if err != nil {
			continue
		}
		if isHydrated {
			hydrated[p] = true
		}
		props := rowProperties(row)
		if stored := overrides[row.ID]; stored != nil {
			for k, v := range stored {
				if v != nil {
					props[k] = v
				}
			}
		} else if stored := overrides[row.Path]; stored != nil {
			for k, v := range stored {
				if v != nil {
					props[k] = v
				}
			}
		}
		props = defaultsForPropertiesWith(props, defaults, sources)
		props["id"] = row.ID
		props["relations"] = relIdx.matching(row.ID, row.Path)
		rows = append(rows, row)
		baseRows = append(baseRows, buildTableRow(row, props, fields))
		extra = append(extra, p)
	}
	if a.RootsDeferred {
		a.Coverage = values.NewCoverage(len(rows), 0, len(rows), true)
	}
	a.Extra = extra
	a.Docs = rows
	a.base = baseRows
	a.Hydrated = hydrated
	a.StoredProps = overrides
	if a.NS != "" && !slices.ContainsFunc(rows, func(r docRow) bool { return tilde(r.Root) == a.NS }) {
		a.NS = ""
	}
	a.List.Columns = propertyColumns(a.base)
	a.reproject()
	if keep != "" {
		a.focusRow(a.idOf(keep))
	}
	if a.ReaderPath != "" && !exists(a.ReaderPath) {
		a.ReaderPath = "" // moved or trashed: the reader follows the cursor again
	}
	if !env.LazyScan {
		env.hydrateAll(a)
	} else {
		env.hydrateVisible(a)
	}
}

func blankZero(n int) any {
	if n == 0 {
		return ""
	}
	return n
}

// reproject applies the root filter, the query, the sort and the grouping,
// keeping the cursor on the same document when it is still shown.
func (a *App) reproject() {
	keep, onRow := a.focusedID()
	var rows []table.Row
	for _, r := range a.base {
		if a.NS == "" || tilde(fmt.Sprint(r.Cells[cellRoot])) == a.NS {
			rows = append(rows, r)
		}
	}
	a.List.Rows = rows
	a.List.Query, a.List.MatchMode = a.Query, a.Match
	a.List.Items()
	a.FilterErr = a.List.FilterErr
	if onRow {
		a.focusRow(keep)
	}
	a.List.Focused()
}

func (a App) filteredCount() int {
	m := a.List.Copy()
	return len(m.Filtered())
}

func (a *App) focusedID() (string, bool) {
	r, ok := a.List.FocusedRow()
	return r.ID, ok
}

// focusedDoc is the document under the cursor.
func (a *App) focusedDoc() (docRow, bool) {
	id, ok := a.focusedID()
	if !ok {
		return docRow{}, false
	}
	i := slices.IndexFunc(a.Docs, func(r docRow) bool { return r.ID == id })
	if i < 0 {
		return docRow{}, false
	}
	return a.Docs[i], true
}

func (a *App) idOf(path string) string {
	if i := slices.IndexFunc(a.Docs, func(r docRow) bool { return r.Path == path }); i >= 0 {
		return a.Docs[i].ID
	}
	return ""
}

func (a *App) focusRow(id string) bool {
	if id == "" {
		return false
	}
	for i, it := range a.List.Items() {
		if !it.Header && it.Row.ID == id {
			a.List.SelectedIdx = i
			a.List.Focused()
			return true
		}
	}
	return false
}

// --- forms: new, rename, move ------------------------------------------------

// docFormData is the form modal's data: what it does and to which file.
type docFormData struct {
	M      *form.Model
	Action string // new, rename, move
	Path   string
}

func (f docFormData) clone() docFormData {
	m := *f.M
	m.Values = maps.Clone(m.Values)
	m.Errors = maps.Clone(m.Errors)
	f.M = &m
	return f
}

func (env *Env) docForm(action string) fn {
	return func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		row, ok := a.focusedDoc()
		definition := catalogValue[map[string]formDefinition]("forms")[action]
		var m *form.Model
		switch action {
		case "new":
			root := a.NS
			if root == "" && ok {
				root = tilde(row.Root)
			}
			if roots := env.St.roots(""); root == "" && len(roots) > 0 {
				root = tilde(roots[0])
			}
			m = rendering.Form(definition.Title, definition.Fields,
				map[string]any{"name": "", "root": root})
		case "rename", "move":
			if !ok {
				a.warn("no document under the cursor")
				return s, nil
			}
			val, title := filepath.Base(row.Path), definition.Title+" "+filepath.Base(row.Path)
			if action == "move" {
				val = tilde(row.Path)
			}
			m = rendering.Form(title, definition.Fields, map[string]any{"to": val})
		}
		m.SubmitLabel = "Apply (enter) · esc cancels"
		return openModal(s, modalForm, "form", docFormData{M: m, Action: action, Path: row.Path}), nil
	}
}

func (env *Env) formCmd(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	old, ok := modalData(s, modalForm).(docFormData)
	if !ok {
		return s, nil
	}
	f := old.clone()
	switch c.ID {
	case "form.clear":
		if i := f.M.ActiveIdx; i >= 0 && i < len(f.M.Specs) {
			f.M.SetValue(f.M.Specs[i].Name, "")
		}
	case form.CmdSubmit:
		res, _ := f.M.HandleCommand(c)
		if !res.Submitted {
			var msgs []string
			for _, name := range res.ErrorFields {
				msgs = append(msgs, name+": "+f.M.Errors[name])
			}
			a.fail("not applied — " + strings.Join(msgs, "; "))
			return setModalData(s, modalForm, f), nil
		}
		if f.Action == "properties" || f.Action == "settings" || f.Action == "relation" {
			next, err := env.applyPropertyForm(s, a, f)
			if err != nil {
				a.fail(err.Error())
				return setModalData(s, modalForm, f), nil
			}
			return next, nil
		}
		val := func(k string) string { v, _ := f.M.Values[k].(string); return strings.TrimSpace(v) }
		switch f.Action {
		case "new":
			row, err := env.St.Create(val("name"), val("root"), nil)
			if err != nil {
				a.fail("new: " + err.Error())
				return setModalData(s, modalForm, f), nil
			}
			env.openPath(a, row.Path)
			a.note("created " + tilde(row.Path))
		default:
			row, err := env.St.Rename(f.Path, val("to"))
			if err != nil {
				a.fail(f.Action + ": " + err.Error())
				return setModalData(s, modalForm, f), nil
			}
			if a.ReaderPath == f.Path {
				a.ReaderPath = ""
			}
			a.Extra = replacePath(a.Extra, f.Path, row.Path)
			env.reload(a, row.Path)
			env.openPath(a, row.Path)
			a.note(fmt.Sprintf("%s → %s", tilde(f.Path), tilde(row.Path)))
		}
		return closeModal(s, modalForm), nil
	default:
		res, _ := f.M.HandleCommand(c)
		s = env.propertyPicker(s, a, f, res)
		if res.Cancelled {
			a.info("cancelled")
			return closeModal(s, modalForm), nil
		}
	}
	return setModalData(s, modalForm, f), nil
}

func replacePath(list []string, from, to string) []string {
	out := slices.Clone(list)
	for i, p := range out {
		if p == from {
			out[i] = to
		}
	}
	return out
}

// --- archive, trash, restore -------------------------------------------------

func (env *Env) archive(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	row, ok := a.focusedDoc()
	if !ok {
		a.warn("no document under the cursor")
		return s, nil
	}
	got, err := env.St.Archive(row.Path, row.Archived)
	if err != nil {
		a.fail(err.Error())
		return s, nil
	}
	a.Extra = replacePath(a.Extra, row.Path, got.Path)
	if got.Archived && !a.ShowArchived && env.St.HideArchived {
		env.reload(a, "")
		a.note("archived " + filepath.Base(row.Path) + " — . shows archived, D there restores")
		return s, nil
	}
	env.reload(a, got.Path)
	if got.Archived {
		a.note("archived " + tilde(got.Path))
	} else {
		a.note("restored " + tilde(got.Path))
	}
	return s, nil
}

func (env *Env) trash(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	row, ok := a.focusedDoc()
	if !ok {
		a.warn("no document under the cursor")
		return s, nil
	}
	if a.prevConfirm != "trash:"+row.Path {
		a.Confirm = "trash:" + row.Path
		a.warn("move " + filepath.Base(row.Path) + " to the system trash? d d again confirms (g u restores)")
		return s, nil
	}
	if err := env.St.TrashDoc(row.Path); err != nil {
		a.fail("trash: " + err.Error())
		return s, nil
	}
	if a.ReaderPath == row.Path {
		a.ReaderPath = ""
	}
	env.reload(a, "")
	a.note("trashed " + tilde(row.Path) + " — g u restores")
	return s, nil
}

// choice is the generic picker modal's data: what a pick does.
type choice struct {
	Kind  string // namespace, restore
	M     *picker.Model
	Field string
	Index int
}

func (env *Env) restorePick(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	list, err := env.St.Trashed()
	if err != nil {
		a.fail(err.Error())
		return s, nil
	}
	if len(list) == 0 {
		a.info("nothing o-md trashed is waiting to be restored")
		return s, nil
	}
	items := make([]picker.Item, len(list))
	for i, t := range list {
		items[i] = picker.Item{ID: t.ID, Title: filepath.Base(t.Path), Subtitle: tilde(t.Path), Keywords: []string{t.Path}}
	}
	m := picker.New("Restore from the system trash", items)
	m.Scope, m.MatchMode = "choose", picker.MatchMode(a.Match)
	return openModal(s, modalChoose, "choose", choice{Kind: "restore", M: m}), nil
}

func (env *Env) namespacePick(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	effects := env.ensureRoots(a)
	counts := map[string]int{}
	var roots []string
	for _, r := range a.base {
		root, _ := r.Cells[cellRoot].(string)
		if counts[root] == 0 {
			roots = append(roots, root)
		}
		counts[root]++
	}
	slices.Sort(roots)
	items := []picker.Item{{ID: "", Title: "All roots", Subtitle: strconv.Itoa(len(a.base)) + " documents"}}
	for _, r := range roots {
		items = append(items, picker.Item{ID: r, Title: r, Subtitle: strconv.Itoa(counts[r]) + " documents"})
	}
	m := picker.New("Show the documents under", items)
	m.Scope, m.MatchMode = "choose", picker.MatchMode(a.Match)
	return openModal(s, modalChoose, "choose", choice{Kind: "namespace", M: m}), effects
}

// pickCmd drives a picker modal (the palette or a choice).
func (env *Env) pickCmd(id string) fn {
	return func(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
		var m picker.Model
		var ch choice
		switch d := modalData(s, id).(type) {
		case *picker.Model:
			m = *d
		case choice:
			ch, m = d, *d.M
		default:
			return s, nil
		}
		store := func() core.State {
			if id == modalPalette {
				return setModalData(s, id, &m)
			}
			ch.M = &m
			return setModalData(s, id, ch)
		}
		switch strings.TrimPrefix(strings.TrimPrefix(c.ID, "palette."), "choose.") {
		case "insert":
			m.AppendQuery(c.Arg("text"))
			return store(), nil
		case "backspace":
			m.BackspaceQuery()
			return store(), nil
		case "close":
			return closeModal(s, id), nil
		}
		m.PageSize = max(s.Height*70/100-4, 1)
		picked, _ := m.HandleCommand(c)
		if m.FilterErr != "" {
			a.warn("regex: " + m.FilterErr)
		}
		if picked == nil {
			return store(), nil
		}
		s = closeModal(s, id)
		if id == modalPalette {
			return s, []core.Effect{dispatch(core.Command{ID: picked.ID, Source: "palette", Actor: core.Actor{Kind: "user"}})}
		}
		switch ch.Kind {
		case "property":
			f, ok := modalData(s, modalForm).(docFormData)
			if ok {
				f = f.clone()
				f.M.SetChoice(ch.Field, ch.Index, picked.ID)
				s = setModalData(s, modalForm, f)
			}
		case "relation":
			s = env.relationForm(s, a, picked.ID)
		case "relation.remove":
			var relation Relation
			if err := json.Unmarshal([]byte(picked.ID), &relation); err != nil {
				a.fail(err.Error())
			} else if err := env.St.RemoveRelation(relation); err != nil {
				a.fail(err.Error())
			} else {
				a.note("relation removed")
			}
		case "namespace":
			a.NS = picked.ID
			a.reproject()
			if a.NS == "" {
				a.info("all roots")
			} else {
				a.info("only " + a.NS + " — g n changes it")
			}
		case "restore":
			path, err := env.St.Restore(picked.ID, "")
			if err != nil {
				a.fail("restore: " + err.Error())
				return s, nil
			}
			env.openPath(a, path)
			a.note("restored " + tilde(path))
		}
		return s, nil
	}
}

// --- palette ---------------------------------------------------------------------

func (env *Env) paletteOpen(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	keys := keysByCommand(env)
	var items []picker.Item
	for _, spec := range env.Specs {
		if spec.HasTag("user") {
			items = append(items, paletteItem(spec, keys))
		}
	}
	for _, spec := range core.MotionSpecs() {
		if !slices.Contains(unusedMotions, spec.ID) {
			items = append(items, paletteItem(spec, keys))
		}
	}
	m := picker.New("Commands", items)
	m.Scope, m.Placeholder, m.MatchMode = "palette", "type to filter commands · tab cycles match mode", picker.MatchMode(a.Match)
	return openModal(s, modalPalette, "palette", m), nil
}

func paletteItem(spec core.CommandSpec, keys map[string][]string) picker.Item {
	sub := spec.Description
	if k := keys[spec.ID]; len(k) > 0 {
		sub += "  [" + strings.Join(k, ", ") + "]"
	}
	return picker.Item{ID: spec.ID, Title: spec.ID, Subtitle: sub, Keywords: []string{spec.Description}}
}

// --- file picker -----------------------------------------------------------------

func (env *Env) filesOpen(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	dir := env.Cwd
	if a.ReaderPath != "" {
		dir = filepath.Dir(a.ReaderPath)
	}
	m, err := pathpicker.New(env.FS, dir, pathpicker.PickFile)
	if err != nil && env.Cwd != "" && dir != env.Cwd {
		m, err = pathpicker.New(env.FS, env.Cwd, pathpicker.PickFile)
	}
	if err != nil {
		a.fail("cannot browse " + dir + ": " + err.Error())
		return s, nil
	}
	m.ShowPreview = true
	m.MatchMode = picker.MatchMode(a.Match)
	m.Reload()
	return openModal(s, modalFiles, "files", m), nil
}

func (env *Env) filesCmd(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	old, ok := modalData(s, modalFiles).(*pathpicker.Model)
	if !ok {
		return s, nil
	}
	m := *old
	var picked *pathpicker.DirEntry
	switch c.ID {
	case "files.insert":
		m.AppendQuery(c.Arg("text"))
	case "files.backspace":
		if m.Query == "" {
			m.Parent()
		} else {
			m.BackspaceQuery()
		}
	case "files.close":
		return closeModal(s, modalFiles), nil
	default:
		m.List().PageSize = max(s.Height*80/100-6, 1)
		picked, _ = m.HandleCommand(c)
	}
	if m.Err != "" {
		a.fail(m.Err)
	}
	s = setModalData(s, modalFiles, &m)
	if picked == nil {
		return s, nil
	}
	env.openPath(a, picked.Path)
	a.Focus = nodeReader
	a.note("opened " + tilde(picked.Path))
	return closeModal(s, modalFiles), nil
}

// --- help -------------------------------------------------------------------------

func (env *Env) helpScroll(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	off, _ := modalData(s, modalHelp).(int)
	total := len(env.helpLines())
	page := max(s.Height*85/100-2, 1)
	n := c.Times()
	switch c.ID {
	case "motion.down":
		off += n
	case "motion.up":
		off -= n
	case "motion.top":
		off = 0
	case "motion.bottom":
		off = total
	case "motion.page.down":
		off += n * page
	case "motion.page.up":
		off -= n * page
	case "motion.half.down":
		off += n * page / 2
	case "motion.half.up":
		off -= n * page / 2
	}
	off = min(max(off, 0), max(total-page, 0))
	return setModalData(s, modalHelp, off), nil
}

func propertyColumns(rows []table.Row) []table.Column {
	columns := listColumns()
	seen := map[string]bool{}
	for _, column := range columns {
		seen[column.Key] = true
	}
	extras := map[string]bool{}
	for _, row := range rows {
		for key := range row.Cells {
			if !seen[key] {
				extras[key] = true
			}
		}
	}
	keys := slices.Sorted(maps.Keys(extras))
	for _, key := range keys {
		columns = append(columns, table.Column{Key: key, Title: key})
	}
	return columns
}
