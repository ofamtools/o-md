package rendering

import (
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/form"
	"reflect"
	"testing"
)

func TestUniversalPropertyForm(t *testing.T) {
	fields := []core.ParamSpec{{Name: "on", Type: core.ParamBool}, {Name: "state", Type: core.ParamString, Enum: []string{"one", "two"}}, {Name: "ref", Type: core.ParamRef}}
	initial := map[string]any{"on": false, "state": "one", "ref": "document:abc", "id": "abc", "kind": "document", "extra": map[string]any{"n": float64(2)}, "relations": []any{map[string]any{"kind": "link", "to": "other"}}}
	for _, title := range []string{"Document", "Settings", "Edit"} {
		m := Form(title, fields, initial)
		if len(m.Specs) != len(initial) {
			t.Fatalf("%s omitted a property", title)
		}
		if m.BoolStyle != form.BoolStyleBadge {
			t.Fatal("bool isn't a badge")
		}
		m.HandleCommand(core.Command{ID: form.CmdToggle})
		if m.Values["on"] != true {
			t.Fatal("bool toggle failed")
		}
		m.Down()
		m.HandleCommand(core.Command{ID: form.CmdToggle})
		if m.Values["state"] != "two" {
			t.Fatal("enum cycle failed")
		}
		m.Down()
		result, _ := m.HandleCommand(core.Command{ID: form.CmdPick})
		if result.PickRef == nil {
			t.Fatal("ref picker absent")
		}
		values, ok := m.Submit()
		if !ok {
			t.Fatalf("invalid form: %v", m.Errors)
		}
		if !reflect.DeepEqual(values["extra"], initial["extra"]) || !reflect.DeepEqual(values["relations"], initial["relations"]) {
			t.Fatalf("structured properties changed type: %#v", values)
		}
	}
}
