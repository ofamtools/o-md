package main

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ofam.dev/o-md/subsystems/rendering"
	"ofam.dev/o-md/subsystems/workspace"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/pathpicker"
	"ofam.dev/ochazuke/widgets/picker"
	"ofam.dev/ochazuke/widgets/table"
)

// geom is where the list and reader land: their visible row/line counts and
// whether they sit side-by-side (else stacked).
type geom struct {
	listW, listH, listRows       int
	readerW, readerH, readerRows int
	side                         bool
}

// geometry mirrors the view's layout: a title line, the split body (list
// and reader), the filter line while typing, and two status lines.
func (env *Env) geometry(a *App, w, h int) geom {
	if w <= 0 || h <= 0 {
		w, h = 120, 32
	}
	body := h - 3
	if a.Typing {
		body--
	}
	body = max(body, 4)
	g := geom{listW: w, listH: body, readerW: w, readerH: body}
	if w >= env.StackW {
		g.side = true
		g.listW = int(math.Round(float64(max(0, w-1)) * a.Ratio))
		g.readerW = max(0, w-1-g.listW)
	} else {
		g.listH = int(math.Round(float64(max(0, body-1)) * a.Ratio))
		g.readerH = max(0, body-1-g.listH)
	}
	g.listRows = max(g.listH-2, 1)
	g.readerRows = max(g.readerH-2, 1)
	return g
}

func textW(s string) int { return utf8.RuneCountInString(s) }

func textNode(t, tone string) ui.ViewNode {
	return ui.ViewNode{Kind: ui.KindText, Tone: tone, Props: map[string]any{"text": t}}
}

func clip(s string, w int) string {
	if r := []rune(s); w > 1 && len(r) > w {
		return string(r[:w-1]) + "…"
	}
	return s
}

func flatLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s)
}

// view builds the whole screen.
func (env *Env) view(s core.State) ui.ViewNode {
	a := appOf(s)
	w := s.Width
	if w <= 0 {
		w = 120
	}
	g := env.geometry(&a, s.Width, s.Height)

	list := a.List.Copy()
	list.PageSize = g.listRows
	listNode := list.View(nodeList)
	listNode.Scope = "list"

	reader := a.Reader
	reader.PageSize = g.readerRows
	readerNode := reader.View(nodeReader)
	if env.Trail != "off" && a.Pair.Location() != "" {
		readerNode.SetTrail([]ui.Crumb{{Label: "Documents", Command: "focus.list"}, {Label: a.Pair.Location(), Command: "property.open"}})
	}

	body := workspace.Project(catalogEntry[ui.ViewNode](env.Catalog, "layout"), []ui.ViewNode{listNode, readerNode}, a.Ratio, g.side)

	children := []ui.ViewNode{a.titleLine(w), body}
	if a.Typing {
		children = append(children, a.inputNode())
	}
	children = append(children, a.infoLine(s, &list, w), env.statusLine(&a, w))
	root := ui.ViewNode{ID: "root", Kind: ui.KindVStack, Children: []ui.ViewNode{
		{ID: "page", Kind: ui.KindVStack, Children: children},
	}}
	for _, m := range s.Modals {
		root.Children = append(root.Children, env.modalView(s, m))
	}
	return root
}

func (a *App) titleLine(w int) ui.ViewNode {
	pane, tone := " LIST ", "badge"
	if a.Focus == nodeReader {
		pane, tone = " READ ", "badge.accent"
	}
	parts := []string{" o-md", fmt.Sprintf("%d docs", len(a.Docs))}
	if a.NS != "" {
		parts = append(parts, "root "+a.NS)
	}
	if a.ShowArchived {
		parts = append(parts, "+archived")
	}
	if a.ReaderPath != "" {
		parts = append(parts, filepath.Base(a.ReaderPath))
	}
	line := strings.Join(parts, " · ") + " "
	from := textW(line)
	line += pane
	spans := []ui.ToneSpan{{From: 0, To: from, Tone: "title"}, {From: from, To: textW(line), Tone: tone}}
	n := textNode(clip(line, w), "title")
	n.Props["spans"] = spans
	return n
}

func (a *App) inputNode() ui.ViewNode {
	label := "/ filter [" + string(a.Match) + "]"
	line := a.QueryLine
	line.Sync(a.Query)
	return ui.ViewNode{ID: nodeFilter, Kind: ui.KindInput, Focusable: true, Title: label, Props: map[string]any{
		"value": a.Query, "cursor": line.Cursor,
		"placeholder": "type to filter · enter keeps · esc clears · tab/alt+m match mode · ↑↓ move",
	}}
}

func (a *App) infoLine(s core.State, list *table.Model, w int) ui.ViewNode {
	var parts []string
	items := list.Items()
	pos := "no docs"
	if len(items) > 0 {
		pos = fmt.Sprintf("%d/%d", list.SelectedIdx+1, len(items))
	}
	if len(list.Filtered()) != len(a.Docs) {
		pos += fmt.Sprintf(" (%d of %d)", len(list.Filtered()), len(a.Docs))
	}
	parts = append(parts, pos)
	if !a.Coverage.Complete() {
		parts = append(parts, fmt.Sprintf("partial coverage: %d visited, %d failed", a.Coverage.Visited(), a.Coverage.Failed()))
	}

	if row, ok := a.focusedDoc(); ok {
		parts = append(parts, clip(tilde(row.Path), 48))
	}
	if h, ok := a.Reader.CurrentHeading(); ok && h.Text != "" {
		parts = append(parts, "§ "+clip(h.Text, 30))
	}
	tone := "muted"
	if a.Query != "" || a.Typing {
		parts = append(parts, fmt.Sprintf("filter %s %q", a.Match, a.Query))
	}
	if a.FilterErr != "" {
		parts = append(parts, "regex error: "+a.FilterErr)
		tone = "error"
	}
	if a.List.SortField != "" && a.List.SortDir != table.SortNone {
		parts = append(parts, sortLabel(a))
	}
	if a.List.GroupField != "" {
		parts = append(parts, "grouped by "+cellNames[a.List.GroupField])
	}
	if in := s.Input; in.Count != nil || len(in.Prefix) > 0 {
		p := strings.Join(in.Prefix, " ")
		if in.Count != nil {
			p = strconv.Itoa(*in.Count) + " " + p
		}
		parts = append(parts, "pending "+strings.TrimSpace(p))
	}
	return textNode(clip(" "+strings.Join(parts, " · "), w), tone)
}

func (env *Env) statusLine(a *App, w int) ui.ViewNode {
	if a.Status != "" {
		return textNode(clip(" "+flatLine(a.Status), w), a.Tone)
	}
	hint := " ? help · : commands · / filter · s sort · g b group · g n root · enter/tab read · t toc · alt+j/k headings · a new · r rename · e edit · q quit"
	if a.Focus == nodeReader {
		hint = " READER · j/k scroll · alt+j/k headings · t toc · n/N links · enter open link · y yank code · e edit · esc/tab list · ? help"
	}
	return textNode(clip(hint, w), "muted")
}

type overlayDefinition struct {
	Presenter string      `json:"presenter"`
	Hint      string      `json:"hint"`
	Node      ui.ViewNode `json:"node"`
}

func (env *Env) modalView(s core.State, f core.Frame) ui.ViewNode {
	definition := catalogEntry[map[string]overlayDefinition](env.Catalog, "overlays")[f.ID]
	presenters := map[string]func(core.State, core.Frame) []ui.ViewNode{"picker": env.pickerNodes, "pathpicker": env.pathNodes, "form": env.formNodes, "help": env.helpNodes}
	var children []ui.ViewNode
	if project := presenters[definition.Presenter]; project != nil {
		children = project(s, f)
	}
	if definition.Hint != "" {
		children = append(children, textNode(definition.Hint, "muted"))
	}
	return rendering.NewModal(definition.Node, children).View()
}
func (env *Env) pickerNodes(s core.State, f core.Frame) []ui.ViewNode {
	var model *picker.Model
	switch value := f.Data.(type) {
	case *picker.Model:
		model = value
	case choice:
		model = value.M
	}
	if model == nil {
		return nil
	}
	copy := *model
	return []ui.ViewNode{copy.View(f.ID)}
}
func (env *Env) pathNodes(s core.State, f core.Frame) []ui.ViewNode {
	model, ok := f.Data.(*pathpicker.Model)
	if !ok || model == nil {
		return nil
	}
	copy := *model
	return []ui.ViewNode{copy.View(f.ID)}
}
func (env *Env) helpNodes(s core.State, f core.Frame) []ui.ViewNode {
	offset, _ := f.Data.(int)
	lines := env.helpLines()
	offset = min(max(offset, 0), len(lines))
	return []ui.ViewNode{textNode(strings.Join(lines[offset:], "\n"), "text")}
}
func (env *Env) formNodes(s core.State, f core.Frame) []ui.ViewNode {
	data, ok := f.Data.(docFormData)
	if !ok || data.M == nil {
		return nil
	}
	copy := data.clone()
	copy.M.PageSize = max(s.Height*80/100-5, 1)
	if env.PropertyLayout == "compact" {
		copy.M.GroupBy = "prefix"
	}
	nodes := []ui.ViewNode{copy.M.View(f.ID)}
	for _, property := range copy.M.Specs {
		if err := copy.M.Errors[property.Name]; err != "" {
			nodes = append(nodes, textNode(property.Name+": "+err, "error"))
		}
	}
	return nodes
}

// --- live help ------------------------------------------------------------------

type keyHelp struct{ Keys, Command, Desc string }

type helpSection struct {
	Mode  string              `json:"mode"`
	Title string              `json:"title"`
	Chain []core.ContextFrame `json:"chain"`
}

var helpSections = catalogValue[[]helpSection]("help")

var classSamples = map[string]string{core.ClassDigit0: "0", core.ClassDigit: "5", core.ClassAlpha: "x", core.ClassPrintable: "x", core.ClassPaste: core.PasteKey, core.ClassAny: "x"}

func resolveWinner(km *core.Keymap, chain []core.ContextFrame, mode string, keys []string) *core.Binding {
	in := core.InputState{}
	for i, k := range keys {
		res := km.Resolve(core.KeyQuery{Chain: chain, Mode: mode, Input: in, Key: k, Text: k})
		in = res.Input
		last := i == len(keys)-1
		switch {
		case !last && res.Outcome == core.Pending:
		case last && (res.Outcome == core.Matched || res.Outcome == core.PushedLayer):
			return res.Trace.Winner
		case last && res.Outcome == core.Pending && res.Trace.Winner != nil:
			return res.Trace.Winner
		default:
			return nil
		}
	}
	return nil
}

func (env *Env) activeBindings(mode string, chain []core.ContextFrame) []keyHelp {
	var out []keyHelp
	seen := map[string]bool{}
	for _, bd := range env.Bindings {
		if bd.Unbind || (bd.Mode != mode && bd.Mode != "") || bd.Command == "" && bd.Layer == nil {
			continue
		}
		keys, label := bd.Keys, strings.Join(bd.Keys, " ")
		if len(keys) == 0 {
			sample, ok := classSamples[bd.Class]
			if !ok {
				continue
			}
			keys, label = []string{sample}, "‹"+bd.Class+"›"
			if bd.Class == core.ClassDigit0 {
				label = "0"
			}
		}
		if seen[label] {
			continue
		}
		win := resolveWinner(env.Km, chain, mode, keys)
		if win == nil || win.Command != bd.Command || !slices.Equal(win.Keys, bd.Keys) || win.Class != bd.Class {
			continue
		}
		seen[label] = true
		desc := bd.Hint
		if spec, ok := env.Km.Commands.Lookup(bd.Command); ok && spec.Description != "" {
			desc = spec.Description
		}
		out = append(out, keyHelp{Keys: label, Command: bd.Command, Desc: desc})
	}
	return out
}

func keysByCommand(env *Env) map[string][]string {
	out := map[string][]string{}
	for _, sec := range helpSections {
		if sec.Mode != "normal" {
			continue
		}
		for _, k := range env.activeBindings("normal", sec.Chain) {
			if !slices.Contains(out[k.Command], k.Keys) {
				out[k.Command] = append(out[k.Command], k.Keys)
			}
		}
	}
	return out
}

func (env *Env) helpLines() []string {
	var lines []string
	for _, sec := range helpSections {
		bs := env.activeBindings(sec.Mode, sec.Chain)
		if len(bs) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, sec.Title)
		for _, k := range bs {
			lines = append(lines, fmt.Sprintf("  %-12s %s  (%s)", k.Keys, k.Desc, k.Command))
		}
	}
	lines = append(lines, "",
		"Counts prefix motions: 10j, 5G. Readline keys work in every input, picker and form.",
		"User bindings, theme and settings load from $XDG_CONFIG_HOME/o-md or ~/.config/o-md.")
	for _, n := range env.Notes {
		lines = append(lines, "config: "+n)
	}
	return lines
}
