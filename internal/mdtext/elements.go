package mdtext

import (
	"ofam.dev/o-md/subsystems/formats"
	"ofam.dev/o-md/subsystems/values"
)

const (
	KindHeading   = "heading"
	KindParagraph = "paragraph"
	KindBullet    = "bullet"   // a bullet list item
	KindNumbered  = "numbered" // an ordered list item
	KindTask      = "task"     // a checklist item ([ ] or [x]), bullet or numbered
	KindTable     = "table"    // one table row (the header row with its delimiter line)
	KindCode      = "code"
	KindQuote     = "quote"
	KindRule      = "rule"
	KindNote      = "note" // a note: a blockquote nested directly under a list item
)

type Element struct {
	Kind  string `json:"kind"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Line  int    `json:"line"` // 1-based source line of Start
	// Level is a heading's level (1 to 6).
	Level int `json:"level,omitempty"`
	// Indent is the column the element starts at (a list item's marker, a
	// note's >); Content the column its text starts at (after a list
	// marker; a note's text after "> ").
	Indent  int `json:"indent,omitempty"`
	Content int `json:"content,omitempty"`
	// Marker is a list item's marker: "-", "*", "+", or the delimiter of an
	// ordered item ("." or ")") with Number its number.
	Marker  string `json:"marker,omitempty"`
	Number  int    `json:"number,omitempty"`
	Checked bool   `json:"checked,omitempty"`
	// Box is a task's box byte offset (see Task.Box), -1 otherwise.
	Box int `json:"-"`
	// List groups the items of one list (an id, the index of its first
	// element), Root the outermost list an item, its notes and its
	// continuations belong to; -1 outside lists.
	List int `json:"-"`
	Root int `json:"-"`
	// Item is the list item a note or a continuation paragraph belongs to
	// (an element index), -1 otherwise.
	Item int `json:"-"`
	// Group is what type jumps count as one: a table's rows share their
	// header's index, the notes of one blockquote share the first note's;
	// every other element is its own index.
	Group int `json:"-"`
	// Header marks a table's header row; Cols is a table row's cell count.
	Header bool `json:"header,omitempty"`
	Cols   int  `json:"cols,omitempty"`
	// Author, Date and Text are a note's: **author** date: text.
	Author   string `json:"author,omitempty"`
	Date     string `json:"date,omitempty"`
	Text     string `json:"text,omitempty"`
	Resolved bool   `json:"resolved,omitempty"` // a note marked done: ✓ after its date
	Sent     bool   `json:"sent,omitempty"`     // a note sent to an agent: · sent after its date
	// ms and me are where the render markers go in the source (-1 for an
	// element with no text to carry them: a rule, an empty item).
	ms, me int
}

// IsItem reports whether the element is a list item of any kind.
func (e Element) IsItem() bool {
	return e.Kind == KindBullet || e.Kind == KindNumbered || e.Kind == KindTask
}

// Ordered reports whether the element is an item of an ordered list.
func (e Element) Ordered() bool { return e.Marker == "." || e.Marker == ")" }

type Note struct {
	ID       string `json:"id"`
	Item     string `json:"item"`
	Path     string `json:"path"`
	ItemLine int    `json:"item_line"`
	Line     int    `json:"line"`
	Author   string `json:"author"`
	Date     string `json:"date"`
	Text     string `json:"text"`
	Checked  *bool  `json:"checked"`
	Resolved bool   `json:"resolved"`
	Sent     bool   `json:"sent"`
	// Element is the note's element index (for ReplyNote, SetResolved).
	Element int `json:"-"`
}

type Task struct {
	Box     int    `json:"box"`
	Checked bool   `json:"checked"`
	Text    string `json:"text"`
	Line    int    `json:"line"`
}

func Elements(source string) []Element {
	raw := formats.Parse(source).Elements()
	out := make([]Element, len(raw))
	for i, v := range raw {
		out[i] = Element{Kind: v.Kind(), Start: v.Start(), End: v.End(), Line: v.Line(), Level: v.Level(), Indent: v.Indent(), Content: v.Content(), Marker: v.Marker(), Number: v.Number(), Checked: v.Checked(), Box: v.Box(), List: v.List(), Root: v.Root(), Item: v.Item(), Group: v.Group(), Header: v.Header(), Cols: v.Cols(), Author: v.Author(), Date: v.Date(), Text: v.Text(), Resolved: v.Resolved(), Sent: v.Sent()}
	}
	return out
}
func valueElement(v Element) values.Element {
	return values.NewElement(map[string]any{"Kind": v.Kind, "Start": v.Start, "End": v.End, "Line": v.Line, "Level": v.Level, "Indent": v.Indent, "Content": v.Content, "Marker": v.Marker, "Number": v.Number, "Checked": v.Checked, "Box": v.Box, "List": v.List, "Root": v.Root, "Item": v.Item, "Group": v.Group, "Header": v.Header, "Cols": v.Cols, "Author": v.Author, "Date": v.Date, "Text": v.Text, "Resolved": v.Resolved, "Sent": v.Sent})
}
func Notes(source string) []Note {
	raw := formats.Parse(source).Notes()
	out := make([]Note, len(raw))
	for i, v := range raw {
		out[i] = Note{ID: v.ID(), Item: v.Item(), Path: v.Path(), ItemLine: v.ItemLine(), Line: v.Line(), Author: v.Author(), Date: v.Date(), Text: v.Text(), Checked: v.Checked(), Resolved: v.Resolved(), Sent: v.Sent(), Element: v.Element()}
	}
	return out
}
func Tasks(source string) []Task {
	raw := formats.Parse(source).Tasks()
	out := make([]Task, len(raw))
	for i, v := range raw {
		out[i] = Task{Box: v.Box(), Checked: v.Checked(), Text: v.Text(), Line: v.Line()}
	}
	return out
}
