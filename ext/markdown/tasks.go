package markdown

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Task is one task list item of a Markdown source, as goldmark (Glamour's
// parser, with the GFM task list extension) finds it: a list item whose
// first line starts with [ ], [x] or [X]. A "- [ ]" inside a code block,
// or anywhere else that is not a list item, is not a task.
type Task struct {
	// Box is the byte offset of the box character, the one between [ and
	// ]: a toggle rewrites that byte and nothing else.
	Box     int    `json:"box"`
	Checked bool   `json:"checked"`
	Text    string `json:"text"` // the item's first line after the box
	Line    int    `json:"line"` // 1-based source line of the box
	// start and end are the byte offsets of the item's text: the first
	// line after the box and its spaces, and the end of the item's first
	// paragraph.
	start, end int
}

// parser is goldmark as Glamour configures it, so the tasks found are the
// ones Glamour draws.
var parser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList))

// Tasks lists the task items of a Markdown source in source order, nested
// items included.
func Tasks(source string) []Task {
	src := []byte(source)
	doc := parser.Parser().Parse(text.NewReader(src))
	var out []Task
	_ = gast.Walk(doc, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		box, ok := n.(*east.TaskCheckBox)
		if !entering || !ok {
			return gast.WalkContinue, nil
		}
		if t, ok := taskOf(src, box); ok {
			out = append(out, t)
		}
		return gast.WalkContinue, nil
	})
	return out
}

// taskOf locates a checkbox in the source: its paragraph's first line
// starts at the [ (after any padding), the box character is the next byte.
func taskOf(src []byte, box *east.TaskCheckBox) (Task, bool) {
	parent := box.Parent()
	if parent == nil || parent.Type() != gast.TypeBlock {
		return Task{}, false
	}
	lines := parent.Lines()
	if lines.Len() == 0 {
		return Task{}, false
	}
	at := lines.At(0).Start
	for at < len(src) && (src[at] == ' ' || src[at] == '\t') {
		at++
	}
	if at+2 >= len(src) || src[at] != '[' || src[at+2] != ']' {
		return Task{}, false
	}
	start := at + 3
	for start < len(src) && (src[start] == ' ' || src[start] == '\t') {
		start++
	}
	eol := len(src)
	if i := bytes.IndexByte(src[start:], '\n'); i >= 0 {
		eol = start + i
	}
	end := lines.At(lines.Len() - 1).Stop
	for end > start && strings.ContainsRune(" \t\r\n", rune(src[end-1])) {
		end--
	}
	return Task{
		Box:     at + 1,
		Checked: box.IsChecked,
		Text:    strings.TrimRight(string(src[start:eol]), " \t\r"),
		Line:    1 + bytes.Count(src[:at], []byte("\n")),
		start:   start,
		end:     max(start, end),
	}, true
}
