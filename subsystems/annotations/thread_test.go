package annotations

import (
	"ofam.dev/o-md/subsystems/formats"
	"ofam.dev/o-md/subsystems/values"
	"strings"
	"testing"
)

func TestAnnotationLifecyclePreservesMarkdown(t *testing.T) {
	source := "# Plan\n\n- [ ] task\n"
	added, err := Apply(formats.Parse(source), values.Annotation{Operation: "add", Item: "task", Author: "owner", Date: "2026-12-08", Text: "check this"})
	if err != nil {
		t.Fatal(err)
	}
	note := Inspect(formats.Parse(added.Source())).Notes()[0]
	resolved, err := Apply(formats.Parse(added.Source()), values.Annotation{Operation: "resolve", ID: note.ID()})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Apply(formats.Parse(resolved.Source()), values.Annotation{Operation: "unresolve", ID: note.ID()})
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Source() != added.Source() {
		t.Fatal("resolve/reopen is not inverse")
	}
	edited, err := Apply(formats.Parse(reopened.Source()), values.Annotation{Operation: "edit", ID: note.ID(), Text: "changed"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(edited.Source(), ": changed") {
		t.Fatal(edited.Source())
	}
	removed, err := Apply(formats.Parse(edited.Source()), values.Annotation{Operation: "delete", ID: note.ID()})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(removed.Source()) != strings.TrimSpace(source) {
		t.Fatalf("delete: %q", removed.Source())
	}
}
