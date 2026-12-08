package rendering

import (
	"encoding/json"
	"maps"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/form"
	"reflect"
	"slices"
	"sort"
)

// PropertyPresentation contains the editable widget used by Show, forms and settings.
type PropertyPresentation struct{ model *form.Model }

func NewPropertyPresentation(title string, properties []core.ParamSpec, values map[string]any) *PropertyPresentation {
	specs := Complete(properties, values)
	m := form.New(title, specs, formValues(specs, values))
	m.BoolStyle = form.BoolStyleBadge
	m.EnumStyle = form.EnumStyleValue
	m.ShowAllFields = true
	return &PropertyPresentation{model: m}
}
func (p *PropertyPresentation) View(id string) ui.ViewNode { return p.model.View(id) }
func (p *PropertyPresentation) Form() *form.Model          { return p.model }
func Form(title string, properties []core.ParamSpec, values map[string]any) *form.Model {
	return NewPropertyPresentation(title, properties, values).Form()
}

// Complete appends undeclared properties; nothing present on a record is omitted.
func Complete(properties []core.ParamSpec, values map[string]any) []core.ParamSpec {
	out := slices.Clone(properties)
	seen := map[string]bool{}
	for _, p := range out {
		seen[p.Name] = true
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		out = append(out, core.ParamSpec{Name: key, Type: kindOf(values[key])})
	}
	return out
}
func kindOf(v any) core.ParamType {
	if v == nil {
		return core.ParamString
	}
	switch reflect.TypeOf(v).Kind() {
	case reflect.Bool:
		return core.ParamBool
	case reflect.Int, reflect.Int64:
		return core.ParamInt
	case reflect.Float32, reflect.Float64:
		return core.ParamFloat
	case reflect.Map, reflect.Slice, reflect.Array, reflect.Struct:
		return core.ParamObject
	default:
		return core.ParamString
	}
}
func formValues(properties []core.ParamSpec, values map[string]any) map[string]any {
	out := maps.Clone(values)
	for _, p := range properties {
		if p.Type == core.ParamObject {
			if value, ok := values[p.Name]; ok {
				if b, err := json.Marshal(value); err == nil {
					out[p.Name] = string(b)
				}
			}
		}
	}
	return out
}

// Cells projects the same complete property vocabulary for an index table.
func Cells(properties []core.ParamSpec, values map[string]any) map[string]any {
	presentation := NewPropertyPresentation("", properties, values)
	return presentation.Cells()
}
func (p *PropertyPresentation) Cells() map[string]any {
	out := map[string]any{}
	for _, property := range p.model.Specs {
		value := p.model.Values[property.Name]
		switch form.KindFor(property) {
		case form.KindBool:
			on, _ := value.(bool)
			out[property.Name] = form.ToggleBadge(form.BadgeLabel(form.FieldStyle{}, true, on, ""), on).Text
		default:
			out[property.Name] = value
		}
	}
	return out
}
