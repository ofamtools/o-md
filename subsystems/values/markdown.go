package values

import "encoding/json"

type Element struct {
	kind     string
	start    int
	end      int
	line     int
	level    int
	indent   int
	content  int
	marker   string
	number   int
	checked  bool
	box      int
	list     int
	root     int
	item     int
	group    int
	header   bool
	cols     int
	author   string
	date     string
	text     string
	resolved bool
	sent     bool
}

func NewElement(data map[string]any) Element {
	return Element{kind: textValue(data["Kind"]), start: integer(data["Start"]), end: integer(data["End"]), line: integer(data["Line"]), level: integer(data["Level"]), indent: integer(data["Indent"]), content: integer(data["Content"]), marker: textValue(data["Marker"]), number: integer(data["Number"]), checked: boolValue(data["Checked"]), box: integer(data["Box"]), list: integer(data["List"]), root: integer(data["Root"]), item: integer(data["Item"]), group: integer(data["Group"]), header: boolValue(data["Header"]), cols: integer(data["Cols"]), author: textValue(data["Author"]), date: textValue(data["Date"]), text: textValue(data["Text"]), resolved: boolValue(data["Resolved"]), sent: boolValue(data["Sent"])}
}

func (v Element) Kind() string { return v.kind }

func (v Element) Start() int { return v.start }

func (v Element) End() int { return v.end }

func (v Element) Line() int { return v.line }

func (v Element) Level() int { return v.level }

func (v Element) Indent() int { return v.indent }

func (v Element) Content() int { return v.content }

func (v Element) Marker() string { return v.marker }

func (v Element) Number() int { return v.number }

func (v Element) Checked() bool { return v.checked }

func (v Element) Box() int { return v.box }

func (v Element) List() int { return v.list }

func (v Element) Root() int { return v.root }

func (v Element) Item() int { return v.item }

func (v Element) Group() int { return v.group }

func (v Element) Header() bool { return v.header }

func (v Element) Cols() int { return v.cols }

func (v Element) Author() string { return v.author }

func (v Element) Date() string { return v.date }

func (v Element) Text() string { return v.text }

func (v Element) Resolved() bool { return v.resolved }

func (v Element) Sent() bool { return v.sent }

func (v Element) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"kind": v.kind, "start": v.start, "end": v.end, "line": v.line, "level": v.level, "indent": v.indent, "content": v.content, "marker": v.marker, "number": v.number, "checked": v.checked, "box": v.box, "list": v.list, "root": v.root, "item": v.item, "group": v.group, "header": v.header, "cols": v.cols, "author": v.author, "date": v.date, "text": v.text, "resolved": v.resolved, "sent": v.sent})
}

type Note struct {
	checked  *bool
	id       string
	item     string
	path     string
	itemLine int
	line     int
	author   string
	date     string
	text     string
	resolved bool
	sent     bool
	element  int
}

func NewNote(data map[string]any) Note {
	return Note{checked: checkedValue(data["Checked"]), id: textValue(data["ID"]), item: textValue(data["Item"]), path: textValue(data["Path"]), itemLine: integer(data["ItemLine"]), line: integer(data["Line"]), author: textValue(data["Author"]), date: textValue(data["Date"]), text: textValue(data["Text"]), resolved: boolValue(data["Resolved"]), sent: boolValue(data["Sent"]), element: integer(data["Element"])}
}

func (v Note) ID() string { return v.id }

func (v Note) Item() string { return v.item }

func (v Note) Path() string { return v.path }

func (v Note) ItemLine() int { return v.itemLine }

func (v Note) Line() int { return v.line }

func (v Note) Author() string { return v.author }

func (v Note) Date() string { return v.date }

func (v Note) Text() string { return v.text }

func (v Note) Resolved() bool { return v.resolved }

func (v Note) Sent() bool { return v.sent }

func (v Note) Element() int { return v.element }

func (v Note) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"id": v.id, "checked": v.checked, "item": v.item, "path": v.path, "item_line": v.itemLine, "line": v.line, "author": v.author, "date": v.date, "text": v.text, "resolved": v.resolved, "sent": v.sent, "element": v.element})
}

type Task struct {
	box     int
	checked bool
	text    string
	line    int
}

func NewTask(data map[string]any) Task {
	return Task{box: integer(data["Box"]), checked: boolValue(data["Checked"]), text: textValue(data["Text"]), line: integer(data["Line"])}
}

func (v Task) Box() int { return v.box }

func (v Task) Checked() bool { return v.checked }

func (v Task) Text() string { return v.text }

func (v Task) Line() int { return v.line }

func (v Task) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"box": v.box, "checked": v.checked, "text": v.text, "line": v.line})
}

func integer(v any) int      { n, _ := v.(int); return n }
func textValue(v any) string { n, _ := v.(string); return n }
func boolValue(v any) bool   { n, _ := v.(bool); return n }

func (v Element) IsItem() bool  { return v.kind == "bullet" || v.kind == "numbered" || v.kind == "task" }
func (v Element) Ordered() bool { return v.marker == "." || v.marker == ")" }

type Markdown struct {
	source   string
	elements []Element
	notes    []Note
	tasks    []Task
}

func NewMarkdown(source string, elements []Element, notes []Note, tasks []Task) Markdown {
	return Markdown{source: source, elements: elements, notes: notes, tasks: tasks}
}
func (v Markdown) Elements() []Element { return append([]Element(nil), v.elements...) }
func (v Markdown) Notes() []Note       { return append([]Note(nil), v.notes...) }
func (v Markdown) Tasks() []Task       { return append([]Task(nil), v.tasks...) }
func (v Markdown) Empty() bool         { return len(v.elements) == 0 }

func checkedValue(v any) *bool {
	if p, ok := v.(*bool); ok && p != nil {
		b := *p
		return &b
	}
	return nil
}
func (v Note) Checked() *bool { return checkedValue(v.checked) }

func (v Markdown) Source() string { return v.source }
