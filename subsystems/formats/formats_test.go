package formats

import "testing"

func TestMarkdownCodecKeepsNestedNotesAndIgnoresFencedTasks(t *testing.T) {
	source := "# H\n\n- [ ] task\n  > **owner** 2026-12-08: note\n\n```\n- [x] not a task\n```\n"
	parsed := Parse(source)
	if len(parsed.Tasks()) != 1 || len(parsed.Notes()) != 1 {
		t.Fatalf("tasks=%d notes=%d", len(parsed.Tasks()), len(parsed.Notes()))
	}
	note := parsed.Notes()[0]
	if note.Text() != "note" || note.Author() != "owner" || note.Checked() == nil || *note.Checked() {
		t.Fatalf("note=%+v", note)
	}
}
