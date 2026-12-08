package formats

import (
	"ofam.dev/o-md/ext/markdown"
	"ofam.dev/o-md/subsystems/values"
)

type engine struct{}

func (engine) parse(source string) values.Markdown {
	return values.NewMarkdown(source, parseElements(source), parseNotes(source), parseTasks(source))
}

func parseElements(source string) []values.Element {
	raw := markdown.Elements(source)
	out := make([]values.Element, len(raw))
	for i, v := range raw {
		out[i] = values.NewElement(map[string]any{"Kind": v.Kind, "Start": v.Start, "End": v.End, "Line": v.Line, "Level": v.Level, "Indent": v.Indent, "Content": v.Content, "Marker": v.Marker, "Number": v.Number, "Checked": v.Checked, "Box": v.Box, "List": v.List, "Root": v.Root, "Item": v.Item, "Group": v.Group, "Header": v.Header, "Cols": v.Cols, "Author": v.Author, "Date": v.Date, "Text": v.Text, "Resolved": v.Resolved, "Sent": v.Sent})
	}
	return out
}

func parseNotes(source string) []values.Note {
	raw := markdown.Notes(source)
	out := make([]values.Note, len(raw))
	for i, v := range raw {
		out[i] = values.NewNote(map[string]any{"Checked": v.Checked, "ID": v.ID, "Item": v.Item, "Path": v.Path, "ItemLine": v.ItemLine, "Line": v.Line, "Author": v.Author, "Date": v.Date, "Text": v.Text, "Resolved": v.Resolved, "Sent": v.Sent, "Element": v.Element})
	}
	return out
}

func parseTasks(source string) []values.Task {
	raw := markdown.Tasks(source)
	out := make([]values.Task, len(raw))
	for i, v := range raw {
		out[i] = values.NewTask(map[string]any{"Box": v.Box, "Checked": v.Checked, "Text": v.Text, "Line": v.Line})
	}
	return out
}

func (engine) render(source, dir string) (string, error) { return markdown.Render(source, dir) }
