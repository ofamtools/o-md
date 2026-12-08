package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"ofam.dev/o-md/internal/mdtext"
	"ofam.dev/o-md/subsystems/annotations"
	"ofam.dev/o-md/subsystems/delivery"
	"ofam.dev/o-md/subsystems/documents"
	"ofam.dev/o-md/subsystems/formats"
	"ofam.dev/o-md/subsystems/values"
	"path/filepath"
)

// args are a command's words: flags anywhere (--name value, --name=value,
// a boolean alone), the rest positional; "--" ends the flags.
type args struct {
	flags map[string]string
	pos   []string
}

func parseArgs(in []string, bools ...string) (args, error) {
	a := args{flags: map[string]string{}}
	isBool := map[string]bool{}
	for _, b := range bools {
		isBool[b] = true
	}
	for i := 0; i < len(in); i++ {
		w := in[i]
		if w == "--" {
			a.pos = append(a.pos, in[i+1:]...)
			break
		}
		if !strings.HasPrefix(w, "--") && !(strings.HasPrefix(w, "-") && len(w) == 2) {
			a.pos = append(a.pos, w)
			continue
		}
		name := strings.TrimLeft(w, "-")
		if k, v, ok := strings.Cut(name, "="); ok {
			a.flags[k] = v
			continue
		}
		if isBool[name] {
			a.flags[name] = "true"
			continue
		}
		if i+1 >= len(in) {
			return a, fmt.Errorf("--%s needs a value", name)
		}
		a.flags[name] = in[i+1]
		i++
	}
	return a, nil
}

func (a args) has(name string) bool { _, ok := a.flags[name]; return ok }

// file is the command's FILE, required.
func (a args) file(cmd string) (string, error) {
	if len(a.pos) == 0 {
		return "", fmt.Errorf("o-md %s needs a FILE", cmd)
	}
	return a.pos[0], nil
}

// text is the words after FILE joined by spaces; "-" reads stdin.
func (a args) text(stdin io.Reader) (string, error) {
	words := a.pos[1:]
	if len(words) == 1 && words[0] == "-" {
		b, err := io.ReadAll(stdin)
		return string(b), err
	}
	if len(words) == 0 {
		return "", errors.New("no note text")
	}
	return strings.Join(words, " "), nil
}

func readText(path string) (string, error) {
	b, err := documents.NewFiles().Read(path)
	return string(b), err
}

// noteOp is one change to a file's notes: exactly one of Item (add a
// note under the first item holding it), Reply, Edit, Resolve, Unresolve
// or Delete (a note id); Text for add, reply and edit. Author is the
// --author given ("" for the caller's own identity).
type noteOp struct {
	Item, Reply, Edit, Resolve, Unresolve, Delete string
	Text, Author                                  string
}

// changeNote applies op to the file at path and answers the id of a note
// it added ("" for the other changes).
func changeNote(path string, op noteOp) (string, error) {
	source, err := readText(path)
	if err != nil {
		return "", err
	}
	caller, _, err := identity(op.Author)
	if err != nil {
		return "", err
	}
	change, err := noteChange(op, caller)
	if err != nil {
		return "", err
	}
	if change.Operation != "add" && change.Operation != "reply" {
		note, err := noteByID(source, change.ID)
		if err != nil {
			return "", err
		}
		if err = mayChange(caller, note); err != nil {
			return "", err
		}
	}
	result, err := annotations.Apply(formats.Parse(source), change)
	if err != nil {
		return "", err
	}
	if err = mdtext.WriteFile(path, result.Source()); err != nil {
		return "", err
	}
	if result.Offset() > 0 {
		parsed := annotations.Inspect(formats.Parse(result.Source()))
		elements := parsed.Elements()
		for _, note := range parsed.Notes() {
			if elements[note.Element()].Start() == result.Offset() {
				return note.ID(), nil
			}
		}
	}
	return "", nil
}
func noteChange(op noteOp, author string) (values.Annotation, error) {
	change := values.Annotation{Author: author, Date: today(), Text: op.Text, Item: op.Item}
	switch {
	case op.Resolve != "":
		change.Operation, change.ID = "resolve", op.Resolve
	case op.Unresolve != "":
		change.Operation, change.ID = "unresolve", op.Unresolve
	case op.Delete != "":
		change.Operation, change.ID = "delete", op.Delete
	case op.Edit != "":
		change.Operation, change.ID = "edit", op.Edit
	case op.Reply != "":
		change.Operation, change.ID = "reply", op.Reply
	case op.Item != "":
		change.Operation = "add"
	default:
		return change, errors.New("a note change needs item, reply, edit, resolve, unresolve or delete")
	}
	return change, nil
}

// cmdNote adds, replies to, edits, resolves, reopens or deletes a note.
func cmdNote(in []string, stdin io.Reader, stdout io.Writer) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	path, err := a.file("note")
	if err != nil {
		return err
	}
	op := noteOp{Item: a.flags["item"], Reply: a.flags["reply"], Edit: a.flags["edit"], Resolve: a.flags["resolve"], Unresolve: a.flags["unresolve"], Delete: a.flags["delete"], Author: a.flags["author"]}
	if !a.has("item") && !a.has("reply") && !a.has("edit") && !a.has("resolve") && !a.has("unresolve") && !a.has("delete") {
		return errors.New("o-md note needs --item MATCH, --reply ID, --edit ID, --resolve ID, --unresolve ID or --delete ID")
	}
	if op.Item != "" || op.Reply != "" || op.Edit != "" {
		if op.Text, err = a.text(stdin); err != nil {
			return err
		}
	}
	id, err := changeNote(path, op)
	if err != nil {
		return err
	}
	if id != "" {
		fmt.Fprintln(stdout, id)
	}
	return nil
}

// cmdNotes prints the notes as JSON Lines, or as one prompt.
func cmdNotes(in []string, stdout io.Writer) error {
	a, err := parseArgs(in, "unresolved", "unsent")
	if err != nil {
		return err
	}
	path, err := a.file("notes")
	if err != nil {
		return err
	}
	src, err := readText(path)
	if err != nil {
		return err
	}
	notes, err := selectNotes(src, a)
	if err != nil {
		return err
	}
	switch a.flags["format"] {
	case "", "jsonl", "json":
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		for _, n := range notes {
			if err := enc.Encode(noteRecord{Note: n, SelfDeclared: selfDeclared(n.Author)}); err != nil {
				return err
			}
		}
		return nil
	case "prompt":
		from, _, err := identity(a.flags["author"])
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, compose(path, src, from, openNotes(notes, false)))
		return err
	}
	return fmt.Errorf("unknown --format %q (jsonl or prompt)", a.flags["format"])
}

// selectNotes are the notes --item, --unresolved and --unsent leave.
func selectNotes(src string, a args) ([]mdtext.Note, error) {
	notes := mdtext.Notes(src)
	if match, ok := a.flags["item"]; ok {
		item, err := mdtext.FindItem(src, match)
		if err != nil {
			return nil, err
		}
		els := mdtext.Elements(src)
		var keep []mdtext.Note
		for _, n := range notes {
			if els[n.Element].Item == item {
				keep = append(keep, n)
			}
		}
		notes = keep
	}
	if a.has("unresolved") || a.has("unsent") {
		notes = openNotes(notes, a.has("unsent"))
	}
	return notes, nil
}

// cmdCheck checks or unchecks the first item matching --item.
func cmdCheck(in []string, check bool) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	cmd := "check"
	if !check {
		cmd = "uncheck"
	}
	path, err := a.file(cmd)
	if err != nil {
		return err
	}
	if !a.has("item") {
		return fmt.Errorf("o-md %s needs --item MATCH", cmd)
	}
	return checkItem(path, a.flags["item"], check)
}

// checkItem checks or unchecks the first checklist item holding match.
func checkItem(path, match string, check bool) error {
	source, err := readText(path)
	if err != nil {
		return err
	}
	checklist := annotations.NewChecklist(formats.Parse(source))
	change := checklist.Uncheck
	if check {
		change = checklist.Check
	}
	next, err := change(match)
	if err != nil {
		return err
	}
	if next == source {
		return nil
	}
	return mdtext.WriteFile(path, next)
}

// agent is one agent pane as mtm agent scan reports it.
type agent struct {
	ID      string `json:"window_id"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Ready   bool   `json:"ready"`
	Harness string `json:"harness_id"`
	Session string `json:"session"`
	Cwd     string `json:"cwd"`
}

// agents lists the agent panes of every session (mtm agent scan).
func agents() ([]agent, error) {
	rows, err := delivery.Agents()
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	var agents []agent
	err = json.Unmarshal(data, &agents)
	return agents, err
}

// cmdSend sends the open, unsent notes to an agent pane as one prompt and
// marks them sent; --dry-run prints the prompt and changes nothing.
func cmdSend(in []string, stdout io.Writer) error { return cmdSendAt(in, stdout, dataDir("")) }

func cmdSendAt(in []string, stdout io.Writer, directory string) error {
	a, err := parseArgs(in, "now", "dry-run")
	if err != nil {
		return err
	}
	path, err := a.file("send")
	if err != nil {
		return err
	}
	if a.has("dry-run") {
		prompt, _, err := sendPrompt(path, a)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, prompt)
		return err
	}
	pane := a.flags["pane"]
	if pane == "" {
		return errors.New("o-md send needs --pane ID (or --dry-run)")
	}
	_, err = sendNotesAt(path, pane, a.has("now"), a, directory)
	return err
}

// sendPrompt is the prompt of the open, unsent notes the args select
// (--item) and their ids.
func sendPrompt(path string, a args) (string, []string, error) {
	_, prompt, ids, err := prepareNotes(path, a)
	return prompt, ids, err
}

func prepareNotes(path string, a args) (string, string, []string, error) {
	src, err := readText(path)
	if err != nil {
		return "", "", nil, err
	}
	notes, err := selectNotes(src, a)
	if err != nil {
		return "", "", nil, err
	}
	notes = openNotes(notes, true)
	if len(notes) == 0 {
		return "", "", nil, errors.New("no open, unsent notes to send")
	}
	from, _, err := identity(a.flags["author"])
	if err != nil {
		return "", "", nil, err
	}
	ids := make([]string, len(notes))
	for i, n := range notes {
		ids[i] = n.ID
	}
	return src, compose(path, src, from, notes), ids, nil
}

func sendNotes(path, pane string, now bool, a args) (int, error) {
	return sendNotesAt(path, pane, now, a, dataDir(""))
}
func sendNotesAt(path, pane string, now bool, a args, directory string) (int, error) {
	source, prompt, ids, err := prepareNotes(path, a)
	if err != nil {
		return 0, err
	}
	snapshot, err := annotations.NewSnapshot(formats.Parse(source), ids)
	if err != nil {
		return 0, err
	}
	sender := delivery.New(documents.NewFiles(), delivery.NewTransport(), filepath.Join(directory, "delivery-receipts.json"))
	return sender.Send(delivery.Plan{Path: path, NoteIDs: ids, Prompt: prompt, Pane: pane, Now: now, Reconcile: func(source string) (string, error) { return snapshot.Mark(formats.Parse(source)) }})
}
