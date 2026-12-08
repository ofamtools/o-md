package annotations

import (
	"errors"
	"ofam.dev/o-md/subsystems/values"
	"regexp"
	"strings"
	"unicode"
)

// NoteMax was the most bytes a note could hold. Since no-refusals N5 a
// note of any length is stored whole (owner rule "no input
// restrictions"); the constant stays for callers that size a field.
const NoteMax = 4096

// noteHead is the start of a new note line: "> **author** date: ".
func noteHead(author, date string, resolved bool) string {
	head := "> **" + author + "**"
	if date != "" {
		head += " " + date
	}
	if resolved {
		head += " ✓"
	}
	return head + ": "
}

// NoteElement is the element index of the note with id (Notes' ID) in
// src, or -1.
func NoteElement(document values.Markdown, id string) int {
	for _, n := range document.Notes() {
		if n.ID() == id {
			return n.Element()
		}
	}
	return -1
}

// CleanNote is note text as it is written: control characters other than
// line ends dropped (a tab is a space), trailing blanks trimmed; any
// length is kept whole. An empty note is kept (record first): it is saved
// empty, for the owner to fill or undo. The error is always nil.
func CleanNote(text string) (string, error) {
	var b strings.Builder
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		switch {
		case r == '\n':
			b.WriteRune(r)
		case r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r):
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(b.String(), " \n")
	out = strings.TrimLeft(out, "\n")
	if strings.TrimSpace(out) == "" {
		return "", nil
	}
	return out, nil
}

// noteInsertion is where a new note under item goes: after the item's
// last note, else after the item's own lines; and the indent of its line
// (the notes', else the item's text column).
func noteInsertion(els []values.Element, item int) (at, indent int) {
	if item < 0 || item >= len(els) {
		return 0, 0
	}
	at, indent = els[item].End(), els[item].Content()
	for k := item + 1; k <= subtreeEnd(els, item); k++ {
		if els[k].Kind() == KindNote && els[k].Item() == item {
			at, indent = els[k].End(), els[k].Indent()
		}
	}
	return at, indent
}

// noteLines is a note's text as quote lines indent cells in: the head
// on the first, "> " before every other.
func noteLines(indent int, head, text string) string {
	pad := strings.Repeat(" ", indent)
	lines := strings.Split(text, "\n")
	var b strings.Builder
	for i, l := range lines {
		if i == 0 {
			b.WriteString(strings.TrimRight(pad+head+l, " ")) // an empty note ends at its colon
			continue
		}
		b.WriteString("\n" + pad + strings.TrimRight("> "+l, " "))
	}
	return b.String()
}

// AddNote is src with a note by author (dated date) added under list
// item element item, after its other notes, and where it starts.
func AddNote(document values.Markdown, item int, author, date, text string) (string, int, error) {
	src := document.Source()
	els := document.Elements()
	if item < 0 || item >= len(els) || !els[item].IsItem() {
		return "", 0, errors.New("notes go under a list item")
	}
	clean, err := CleanNote(text)
	if err != nil {
		return "", 0, err
	}
	at, indent := noteInsertion(els, item)
	line := "\n" + noteLines(indent, noteHead(author, date, false), clean)
	return src[:at] + line + src[at:], at + 1, nil
}

// ReplyNote is src with a note by author added right after note element
// note, in the same quote.
func ReplyNote(document values.Markdown, note int, author, date, text string) (string, int, error) {
	src := document.Source()
	els := document.Elements()
	if note < 0 || note >= len(els) || els[note].Kind() != KindNote {
		return "", 0, errors.New("no such note")
	}
	clean, err := CleanNote(text)
	if err != nil {
		return "", 0, err
	}
	at := els[note].End()
	line := "\n" + noteLines(els[note].Indent(), noteHead(author, date, false), clean)
	return src[:at] + line + src[at:], at + 1, nil
}

// SetResolved is src with note n marked resolved (a ✓ after its date) or
// open; only the head of its first line changes.
func SetResolved(src string, n values.Element, resolved bool) (string, error) {
	return SetFlags(src, n, resolved, n.Sent())
}

// SetSent is src with note n marked sent (· sent after its date) or not.
func SetSent(src string, n values.Element, sent bool) (string, error) {
	return SetFlags(src, n, n.Resolved(), sent)
}

// SetFlags rewrites note n's flags, after its date: " ✓" when resolved,
// " · sent" when sent. Only those bytes of its first line change.
func SetFlags(src string, n values.Element, resolved, sent bool) (string, error) {
	if n.Kind() != KindNote || n.Author() == "" {
		return "", errors.New("no note selected")
	}
	lineEnd := strings.IndexByte(src[n.Start():], '\n')
	if lineEnd < 0 {
		lineEnd = len(src) - n.Start()
	}
	line := src[n.Start() : n.Start()+lineEnd]
	k := strings.IndexByte(line, '>')
	if k < 0 {
		return "", errors.New("no note selected")
	}
	k++
	if k < len(line) && line[k] == ' ' {
		k++
	}
	m := noteAuthor.FindStringSubmatchIndex(line[k:])
	if m == nil {
		return "", errors.New("no note selected")
	}
	base := n.Start() + k
	flags := ""
	if resolved {
		flags += " ✓"
	}
	if sent {
		flags += " · sent"
	}
	at, end := base+m[3]+2, base+m[3]+2 // after **author**
	if m[4] >= 0 {
		at, end = base+m[5], base+m[5]
	}
	if m[6] >= 0 {
		end = base + m[7]
	}
	return src[:at] + flags + src[end:], nil
}

var noteAuthor = regexp.MustCompile(`^\*\*([^*\n]+)\*\*(?:[ \t]+(\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2})?))?((?:[ \t]*(?:✓|· sent))*)[ \t]*:[ \t]?`)

func subtreeEnd(els []values.Element, i int) int {
	e := els[i]
	if !e.IsItem() {
		return i
	}
	j := i
	for j+1 < len(els) {
		n := els[j+1]
		if n.Root() != e.Root() || n.Root() < 0 || n.Indent() <= e.Indent() && !(n.Kind() == KindNote && n.Item() == i) {
			break
		}
		j++
	}
	return j
}

const KindNote = "note"
