package annotations

import (
	"errors"
	"fmt"
	"ofam.dev/o-md/subsystems/values"
	"regexp"
	"sort"
	"strings"
)

type Checklist struct{ document values.Markdown }

func NewChecklist(document values.Markdown) *Checklist { return &Checklist{document: document} }
func (c *Checklist) Find(match string) (int, error) {
	want := strings.ToLower(strings.TrimSpace(match))
	if want == "" {
		return -1, errors.New("--item needs some text to match")
	}
	for i, element := range c.document.Elements() {
		if element.IsItem() && strings.Contains(strings.ToLower(c.text(element)), want) {
			return i, nil
		}
	}
	return -1, c.closest(match, want)
}
func (c *Checklist) text(element values.Element) string {
	source := c.document.Source()
	raw := strings.TrimRight(strings.SplitN(source[element.Start():element.End()], "\n", 2)[0], "\r")
	if match := itemMarker.FindStringIndex(raw); match != nil {
		return strings.TrimSpace(raw[match[1]:])
	}
	return strings.TrimSpace(raw)
}

var itemMarker = regexp.MustCompile(`^([ \t]*)([-*+]|(\d{1,9})([.)]))([ \t]+|$)(\[([ xX])\][ \t]*)?`)

type matchScore struct {
	text  string
	score int
}

func (m matchScore) Text() string { return m.text }
func (m matchScore) Score() int   { return m.score }
func (c *Checklist) closest(match, want string) error {
	candidates := []matchScore{}
	for _, element := range c.document.Elements() {
		if !element.IsItem() {
			continue
		}
		text := c.text(element)
		score := similarity(strings.ToLower(text), want)
		if score > 0 {
			candidates = append(candidates, matchScore{text: text, score: score})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Score() > candidates[j].Score() })
	message := fmt.Sprintf("no list item matches %q", match)
	if len(candidates) > 0 {
		message += "; closest:"
		for _, candidate := range candidates[:min(5, len(candidates))] {
			message += "\n  " + candidate.Text()
		}
	}
	return errors.New(message)
}
func similarity(text, want string) int {
	score := 0
	for _, word := range strings.Fields(want) {
		if strings.Contains(text, word) {
			score += 2 * len(word)
		}
	}
	return score + common(text, want)
}
func common(text, want string) int {
	best, run, j := 0, 0, 0
	for i := 0; i < len(text) && j < len(want); i++ {
		if text[i] == want[j] {
			run++
			j++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}
func (c *Checklist) Check(match string) (string, error)   { return c.check(match, true) }
func (c *Checklist) Uncheck(match string) (string, error) { return c.check(match, false) }
func (c *Checklist) check(match string, checked bool) (string, error) {
	index, err := c.Find(match)
	if err != nil {
		return "", err
	}
	element := c.document.Elements()[index]
	if element.Kind() != "task" || element.Box() < 0 {
		return "", fmt.Errorf("%q is not a checklist item", c.text(element))
	}
	source := c.document.Source()
	character := " "
	if checked {
		character = "x"
	}
	if (source[element.Box()] != ' ') == checked {
		return source, nil
	}
	return source[:element.Box()] + character + source[element.Box()+1:], nil
}
