package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"ofam.dev/o-md/subsystems/rendering"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/picker"
	"ofam.dev/ochazuke/widgets/table"
)

func (c *cli) properties(in []string) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	if len(a.pos) == 0 {
		return fmt.Errorf("property needs ID|PATH")
	}
	patch := map[string]any{}
	for _, assignment := range a.pos[1:] {
		name, text, ok := strings.Cut(assignment, "=")
		if !ok {
			return fmt.Errorf("property assignment must be NAME=VALUE: %q", assignment)
		}
		var value any
		if json.Unmarshal([]byte(text), &value) != nil {
			value = text
		}
		patch[name] = value
	}
	ref := a.pos[0]
	if len(patch) > 0 {
		row, err := applyRecordProperties(c.st, ref, patch)
		if err != nil {
			return err
		}
		ref = row.ID
	}
	values, err := c.st.Properties(ref)
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, values)
}
func (c *cli) relations(in []string) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	path, err := c.doc(a, "relations")
	if err != nil {
		return err
	}
	row, err := c.st.Row(path)
	if err != nil {
		return err
	}
	relations, err := c.st.Relations(func(r Relation) bool {
		return r.From == row.ID || r.To == row.ID || r.FormerFrom == row.ID || r.FormerTo == row.ID || r.From == path || r.To == path || r.FormerFrom == path || r.FormerTo == path
	})
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, relations)
}
func (c *cli) relate(in []string) error   { return c.relationChange(in, false) }
func (c *cli) unrelate(in []string) error { return c.relationChange(in, true) }
func (c *cli) relationChange(in []string, remove bool) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	if len(a.pos) != 3 {
		return fmt.Errorf("relation needs ID|PATH KIND TARGET")
	}
	path, err := c.st.Resolve(a.pos[0])
	if err != nil {
		return err
	}
	row, err := c.st.Row(path)
	if err != nil {
		return err
	}
	relation := Relation{From: row.ID, Kind: a.pos[1], To: a.pos[2], Text: a.flags["text"]}
	if payload := a.flags["json"]; payload != "" {
		if err := json.Unmarshal([]byte(payload), &relation); err != nil {
			return err
		}
	}
	if remove {
		err = c.st.RemoveRelation(relation)
	} else {
		err = c.st.PutRelation(relation)
	}
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, relation)
}
func (env *Env) propertyOpen(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	row, ok := a.focusedDoc()
	if !ok {
		a.warn("no document under the cursor")
		return s, nil
	}
	values, err := env.St.Properties(row.ID)
	if err != nil {
		a.fail(err.Error())
		return s, nil
	}
	return env.openPropertyForm(s, "properties", row.ID, row.Title, docFields(), values), nil
}
func (env *Env) settingsOpen(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	return env.openPropertyForm(s, "settings", "", "Settings", catalogEntry[[]core.ParamSpec](env.Catalog, "settings-fields"), catalogEntry[map[string]any](env.Catalog, "settings")), nil
}
func (env *Env) openPropertyForm(s core.State, action, ref, title string, properties []core.ParamSpec, values map[string]any) core.State {
	model := rendering.Form(title, properties, values)
	model.SubmitLabel = "Apply (enter) · esc cancels"
	return openModal(s, modalForm, "form", docFormData{M: model, Action: action, Path: ref})
}
func (env *Env) applyPropertyForm(s core.State, a *App, f docFormData) (core.State, error) {
	values := maps.Clone(f.M.Values)
	for key, value := range f.M.TypedValues() {
		values[key] = value
	}
	switch f.Action {
	case "properties":
		row, err := applyRecordProperties(env.St, f.Path, values)
		if err != nil {
			return s, err
		}
		env.reload(a, row.Path)
		a.note("properties saved")
	case "settings":
		data, err := json.MarshalIndent(values, "", "  ")
		if err != nil {
			return s, err
		}
		if err = env.Catalog.Apply("settings", data); err != nil {
			return s, err
		}
		env.applySettings(a, values)
		a.note("settings saved")
	case "relation":
		data, err := json.Marshal(values)
		if err != nil {
			return s, err
		}
		var relation Relation
		if err = json.Unmarshal(data, &relation); err != nil {
			return s, err
		}
		if err = env.St.PutRelation(relation); err != nil {
			return s, err
		}
		a.note("relation saved")
	}
	return closeModal(s, modalForm), nil
}
func (env *Env) relationList(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	return env.relationChoices(s, a, "relation")
}
func (env *Env) relationRemove(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	return env.relationChoices(s, a, "relation.remove")
}
func (env *Env) relationChoices(s core.State, a *App, action string) (core.State, []core.Effect) {
	row, ok := a.focusedDoc()
	if !ok {
		a.warn("no document under the cursor")
		return s, nil
	}
	rs, err := env.St.Relations(func(r Relation) bool {
		return r.From == row.ID || r.To == row.ID || r.FormerFrom == row.ID || r.FormerTo == row.ID || r.From == row.Path || r.To == row.Path || r.FormerFrom == row.Path || r.FormerTo == row.Path
	})
	if err != nil {
		a.fail(err.Error())
		return s, nil
	}
	items := []picker.Item{}
	if action == "relation" {
		items = append(items, picker.Item{ID: "", Title: "Create a relation"})
	}
	for _, r := range rs {
		payload, _ := json.Marshal(r)
		items = append(items, picker.Item{ID: string(payload), Title: r.Kind + " · " + r.To, Subtitle: r.Text})
	}
	m := picker.New("Relations", items)
	m.Scope = "choose"
	return openModal(s, modalChoose, "choose", choice{Kind: action, M: m}), nil
}
func (env *Env) relationForm(s core.State, a *App, payload string) core.State {
	var initial map[string]any
	if payload != "" {
		_ = json.Unmarshal([]byte(payload), &initial)
	}
	if initial == nil {
		initial = map[string]any{}
		if row, ok := a.focusedDoc(); ok {
			initial["from"] = row.ID
		}
	}
	return env.openPropertyForm(s, "relation", "", "Relation", catalogValue[[]core.ParamSpec]("relation-fields"), initial)
}
func (env *Env) propertyPicker(s core.State, a *App, f docFormData, result form.FormResult) core.State {
	var field string
	var options []string
	index := -1
	if r := result.PickEnum; r != nil {
		field, options, index = r.Field, r.Choices, r.ItemIndex
	}
	if r := result.PickRef; r != nil {
		env.ensureRoots(a)
		field = r.Field
		for _, row := range a.Docs {
			options = append(options, row.ID)
		}
	}
	if r := result.PickPath; r != nil {
		env.ensureRoots(a)
		field = r.Field
		for _, row := range a.Docs {
			options = append(options, row.Path)
		}
	}
	if field == "" {
		return s
	}
	items := make([]picker.Item, len(options))
	for i, value := range options {
		items[i] = picker.Item{ID: value, Title: value}
	}
	m := picker.New("Choose "+field, items)
	m.Scope = "choose"
	return openModal(s, modalChoose, "choose", choice{Kind: "property", M: m, Field: field, Index: index})
}

type formDefinition struct {
	Title  string           `json:"title"`
	Fields []core.ParamSpec `json:"fields"`
}

func propertyDefaults() map[string]any { return catalogValue[map[string]any]("property-defaults") }
func defaultsForProperties(values map[string]any) map[string]any {
	out := propertyDefaults()
	for target, source := range catalogValue[map[string]string]("property-default-sources") {
		if value, ok := values[source]; ok {
			out[target] = value
		}
	}
	maps.Copy(out, values)
	return out
}

func (env *Env) applySettings(a *App, values map[string]any) {
	data, _ := json.Marshal(values)
	settings, _ := config.LoadSettings(data, defaultSettings)
	env.Ratio = settings.Float("listRatio", env.Ratio)
	env.StackW = settings.Int("stackWidth", env.StackW)
	env.Trail = settings.String("trail.placement", env.Trail)
	env.PropertyLayout = settings.String("properties.layout", env.PropertyLayout)
	env.Match = table.MatchMode(settings.String("matchMode", string(env.Match)))
	a.Ratio, a.Match = env.Ratio, env.Match
	env.St.Roots = settings.Strings(rootsSetting, env.St.Roots)
	env.St.HideArchived = settings.Bool("docs.hide-archived", env.St.HideArchived)
	env.LazyScan = settings.Bool("docs.lazy-scan", env.LazyScan)
	if !env.LazyScan {
		a.RootsDeferred = false
	}
	env.reload(a, a.ReaderPath)
}
