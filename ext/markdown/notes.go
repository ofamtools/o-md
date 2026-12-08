package markdown

import (
	"strconv"
	"strings"
)

// ItemText is a list item's text: its first line after the marker and box.
func ItemText(src string, e Element) string {
	raw := strings.TrimRight(strings.SplitN(src[e.Start:e.End], "\n", 2)[0], "\r")
	if m := itemMarker.FindStringIndex(raw); m != nil {
		return strings.TrimSpace(raw[m[1]:])
	}
	return strings.TrimSpace(raw)
}

// Note is one note as o-md notes lists it.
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

// Items are the list items of src (element indexes) in source order.
func Items(els []Element) []int {
	var out []int
	for i, e := range els {
		if e.IsItem() {
			out = append(out, i)
		}
	}
	return out
}

// ItemPath is a list item's place: its ancestor items' texts, outermost
// first, then its own, joined by " › ".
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

// Notes lists every note of src. A note's ID is its item's place among
// the list items (from 1) and its own among the item's notes:
// "12.2" is the second note under the twelfth item. It stays the same
// until the file is edited.
func Notes(src string) []Note {
	els := Elements(src)
	ordinal := map[int]int{}
	for k, i := range Items(els) {
		ordinal[i] = k + 1
	}
	count := map[int]int{}
	var out []Note
	for i, e := range els {
		if e.Kind != KindNote || e.Item < 0 {
			continue
		}
		count[e.Item]++
		item := els[e.Item]
		n := Note{
			ID: strconv.Itoa(ordinal[e.Item]) + "." + strconv.Itoa(count[e.Item]), Item: ItemText(src, item), Path: ItemPath(src, els, e.Item),
			ItemLine: item.Line, Line: e.Line, Author: e.Author, Date: e.Date, Text: e.Text, Resolved: e.Resolved, Sent: e.Sent, Element: i,
		}
		if item.Kind == KindTask {
			c := item.Checked
			n.Checked = &c
		}
		out = append(out, n)
	}
	return out
}
