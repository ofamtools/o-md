package mdtext

import (
	"ofam.dev/o-md/subsystems/annotations"
	"ofam.dev/o-md/subsystems/formats"
	"regexp"
	"strings"
)

const NoteMax = annotations.NoteMax

func NoteElement(src, id string) int        { return annotations.NoteElement(formats.Parse(src), id) }
func CleanNote(text string) (string, error) { return annotations.CleanNote(text) }
func AddNote(src string, item int, author, date, text string) (string, int, error) {
	return annotations.AddNote(formats.Parse(src), item, author, date, text)
}
func ReplyNote(src string, note int, author, date, text string) (string, int, error) {
	return annotations.ReplyNote(formats.Parse(src), note, author, date, text)
}
func SetResolved(src string, n Element, resolved bool) (string, error) {
	return annotations.SetResolved(src, valueElement(n), resolved)
}
func SetSent(src string, n Element, sent bool) (string, error) {
	return annotations.SetSent(src, valueElement(n), sent)
}
func SetFlags(src string, n Element, resolved, sent bool) (string, error) {
	return annotations.SetFlags(src, valueElement(n), resolved, sent)
}
func ItemText(src string, e Element) string {
	raw := strings.TrimRight(strings.SplitN(src[e.Start:e.End], "\n", 2)[0], "\r")
	if m := itemMarker.FindStringIndex(raw); m != nil {
		return strings.TrimSpace(raw[m[1]:])
	}
	return strings.TrimSpace(raw)
}

func Items(els []Element) []int {
	var out []int
	for i, e := range els {
		if e.IsItem() {
			out = append(out, i)
		}
	}
	return out
}

func ItemPath(src string, els []Element, item int) string {
	var parts []string
	for k := item; k >= 0; k = els[k].Item {
		parts = append([]string{ItemText(src, els[k])}, parts...)
		if !els[k].IsItem() {
			break
		}
	}
	return strings.Join(parts, " › ")
}

func FindItem(src, match string) (int, error) {
	return annotations.NewChecklist(formats.Parse(src)).Find(match)
}

var itemMarker = regexp.MustCompile(`^([ \t]*)([-*+]|(\d{1,9})([.)]))([ \t]+|$)(\[([ xX])\][ \t]*)?`)
