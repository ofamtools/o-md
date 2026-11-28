package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The command line: each subcommand is one atomic verb over the store.
// Flags may come anywhere after the subcommand (parseArgs); --data DIR
// works before or after it.

// subcommands maps each word to its runner and one usage line.
var subcommands = map[string]struct {
	run   func(c *cli, a []string) error
	usage string
}{
	"list":    {(*cli).list, "o-md list [--root DIR] [--archived] [--scratch] [--format table|json|paths]"},
	"show":    {(*cli).show, "o-md show ID|PATH [--json]            print the document's Markdown (--json: its record)"},
	"read":    {(*cli).show, "o-md read ID|PATH [--json]            (= show)"},
	"new":     {(*cli).create, "o-md new [NAME] [--root DIR] [--content TEXT|-]   create NAME.md (never over a file)"},
	"create":  {(*cli).create, "o-md create [NAME] [--root DIR] [--content TEXT|-]   (= new)"},
	"rename":  {(*cli).rename, "o-md rename ID|PATH TO               rename (a name) or move (a path); never overwrites"},
	"move":    {(*cli).rename, "o-md move ID|PATH TO                 (= rename)"},
	"archive": {(*cli).archive, "o-md archive ID|PATH                 move the document under ROOT/.archive"},
	"restore": {(*cli).restore, "o-md restore ID|PATH                 bring it back from .archive or the system trash"},
	"trash":   {(*cli).trash, "o-md trash [list] | o-md trash ID|PATH   list trashed documents, or move one to the system trash"},
	"scratch": {(*cli).scratch, "o-md scratch [--json]                list scratch buffers, newest first"},
	"notes":   {(*cli).notes, "o-md notes FILE [--item MATCH] [--unresolved] [--unsent] [--format jsonl|prompt]"},
	"note":    {(*cli).note, "o-md note FILE --item MATCH|--reply ID|--edit ID|--resolve ID|--unresolve ID|--delete ID [--author NAME] [TEXT|-]"},
	"check":   {(*cli).check, "o-md check FILE --item MATCH"},
	"uncheck": {(*cli).uncheck, "o-md uncheck FILE --item MATCH"},
	"send":    {(*cli).send, "o-md send FILE --pane ID [--now] [--dry-run]"},
	"render":  {(*cli).render, "o-md render ID|PATH|- [--out FILE] [--title TITLE]   the document as a standalone HTML page (--out: write FILE, print its path)"},
	"open":    {(*cli).open, "o-md open ID|PATH|- [--no-render] [--static] [--title TITLE]   open the document in the web viewer: mtm's live page when its daemon serves it, else a rendered page (--static: always)"},
	"catalog": {(*cli).catalog, "o-md catalog                         the extension manifest (JSON) a host mounts"},
	"query":   {(*cli).query, "o-md query [TEXT]                    the documents as {\"items\": [...], \"total\": n} (read-only)"},
}

// subcommandOrder is the order usage lists them in.
var subcommandOrder = []string{"list", "show", "read", "new", "create", "rename", "move", "archive", "restore", "trash", "scratch", "notes", "note", "check", "uncheck", "send", "render", "open", "catalog", "query"}

func usageText() string {
	var b strings.Builder
	b.WriteString("Usage:\n  o-md [--data DIR] [FILE|DIR|-]     the document browser and reader (FILE opens it; DIR is the only root; - reads stdin)\n  o-md -r                            open the newest scratch buffer in the reader\n")
	for _, name := range subcommandOrder {
		fmt.Fprintf(&b, "  %s\n", subcommands[name].usage)
	}
	b.WriteString(`  o-md --version | --smoke | --help

The list walks docs.roots (settings.json; $O_MD_ROOTS overrides, ` + string(os.PathListSeparator) + ` between) and
the host's project directories ($MTM_PROJECT_DIRS: top-level *.md and docs/**/*.md).
Identities and scratch buffers live in --data, else $O_MD_DATA, else $XDG_DATA_HOME/o-md,
else ~/.local/share/o-md. Settings, bindings and themes load from $XDG_CONFIG_HOME/o-md
(else ~/.config/o-md). In the browser press ? for the live key help, : for commands.`)
	return b.String()
}

// cli is one command-line run.
type cli struct {
	st     *Store
	stdin  io.Reader
	stdout io.Writer
	// browse shows a file in the web viewer (tests replace it).
	browse func(target string) error
	// daemonURL answers the running mtm daemon's page for a document, when
	// it serves one (nil: none; tests replace it).
	daemonURL func(absPath string) (string, bool)
	// static is web.useDaemon turned off: open never asks the daemon.
	static bool
}

// splitDataArgs removes --data DIR (before or after the subcommand).
func splitDataArgs(argv []string) ([]string, string, error) {
	out := make([]string, 0, len(argv))
	data := ""
	for i := 0; i < len(argv); i++ {
		if argv[i] == "--data" {
			i++
			if i >= len(argv) {
				return nil, "", errors.New("--data needs a directory")
			}
			data = argv[i]
		} else if value, ok := strings.CutPrefix(argv[i], "--data="); ok {
			data = value
		} else {
			out = append(out, argv[i])
		}
	}
	return out, data, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// doc is the path a command's first positional names (an id or a path).
func (c *cli) doc(a args, cmd string) (string, error) {
	if len(a.pos) == 0 {
		return "", fmt.Errorf("o-md %s needs a document: an id or a path", cmd)
	}
	return c.st.Resolve(a.pos[0])
}

func shortTime(rfc string) string {
	t, err := time.Parse(time.RFC3339Nano, rfc)
	if err != nil {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

func (c *cli) list(in []string) error {
	a, err := parseArgs(in, "archived", "scratch", "json")
	if err != nil {
		return err
	}
	var rows []docRow
	if a.has("scratch") {
		rows, err = c.st.ScratchRows()
	} else {
		rows, err = c.st.List(a.flags["root"], a.has("archived"))
	}
	if err != nil {
		return err
	}
	format := a.flags["format"]
	if a.has("json") {
		format = "json"
	}
	switch format {
	case "json":
		return writeJSON(c.stdout, rows)
	case "paths":
		for _, r := range rows {
			fmt.Fprintln(c.stdout, r.Path)
		}
		return nil
	case "", "table":
		for _, r := range rows {
			fmt.Fprintf(c.stdout, "%-16s  %3d  %3d  %s  (%s)\n", shortTime(r.Modified), r.OpenTasks, r.OpenNotes, r.Title, tilde(r.Path))
		}
		return nil
	}
	return fmt.Errorf("unknown --format %q (table, json or paths)", format)
}

func (c *cli) show(in []string) error {
	a, err := parseArgs(in, "json")
	if err != nil {
		return err
	}
	path, err := c.doc(a, "show")
	if err != nil {
		return err
	}
	if a.has("json") {
		row, err := c.st.Row(path)
		if err != nil {
			return err
		}
		return writeJSON(c.stdout, row)
	}
	src, err := readText(path)
	if err != nil {
		return err
	}
	_, err = io.WriteString(c.stdout, src)
	return err
}

func (c *cli) create(in []string) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	var content *string
	if v, ok := a.flags["content"]; ok {
		if v == stdinWord {
			b, err := io.ReadAll(c.stdin)
			if err != nil {
				return err
			}
			v = string(b)
		}
		content = &v
	}
	name := strings.Join(a.pos, " ")
	row, err := c.st.Create(name, a.flags["root"], content)
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, row)
}

func (c *cli) rename(in []string) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	if len(a.pos) != 2 {
		return errors.New("o-md rename needs a document and where to: ID|PATH TO")
	}
	path, err := c.doc(a, "rename")
	if err != nil {
		return err
	}
	row, err := c.st.Rename(path, a.pos[1])
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, row)
}

func (c *cli) archive(in []string) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	path, err := c.doc(a, "archive")
	if err != nil {
		return err
	}
	row, err := c.st.Archive(path, false)
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, row)
}

// restore brings a document back: out of .archive when it lies there,
// else out of the system trash.
func (c *cli) restore(in []string) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	if len(a.pos) == 0 {
		return errors.New("o-md restore needs a document: an id or a path")
	}
	if path, err := c.st.Resolve(a.pos[0]); err == nil && exists(path) {
		row, err := c.st.Archive(path, true)
		if err != nil {
			return err
		}
		return writeJSON(c.stdout, row)
	}
	path, err := c.st.Restore(a.pos[0], "")
	if err != nil {
		return err
	}
	row, err := c.st.Row(path)
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, row)
}

func (c *cli) trash(in []string) error {
	a, err := parseArgs(in, "json")
	if err != nil {
		return err
	}
	if len(a.pos) == 0 || a.pos[0] == "list" {
		list, err := c.st.Trashed()
		if err != nil {
			return err
		}
		if a.has("json") {
			return writeJSON(c.stdout, list)
		}
		for _, t := range list {
			fmt.Fprintf(c.stdout, "%s  %s\n", t.ID, tilde(t.Path))
		}
		return nil
	}
	path, err := c.doc(a, "trash")
	if err != nil {
		return err
	}
	if err := c.st.TrashDoc(path); err != nil {
		return err
	}
	return writeJSON(c.stdout, map[string]string{"trashed": path})
}

func (c *cli) scratch(in []string) error {
	a, err := parseArgs(in, "json")
	if err != nil {
		return err
	}
	files, err := scratchFiles(c.st.dataDir())
	if err != nil {
		return err
	}
	if a.has("json") {
		enc := json.NewEncoder(c.stdout)
		for _, f := range files {
			if err := enc.Encode(f); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range files {
		fmt.Fprintf(c.stdout, "%s  %s  %s\n", f.Modified.Format("2006-01-02 15:04"), filepath.Base(f.Path), oneLine(f.First, 60))
	}
	return nil
}

func (c *cli) notes(in []string) error   { return cmdNotes(in, c.stdout) }
func (c *cli) note(in []string) error    { return cmdNote(in, c.stdin, c.stdout) }
func (c *cli) send(in []string) error    { return cmdSend(in, c.stdout) }
func (c *cli) catalog(in []string) error { return writeJSON(c.stdout, manifest()) }

func (c *cli) query(in []string) error {
	a, err := parseArgs(in, "archived")
	if err != nil {
		return err
	}
	res, err := queryDocs(c.st, strings.Join(a.pos, " "), a.has("archived"))
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, res)
}

func (c *cli) check(in []string) error   { return cmdCheck(in, true) }
func (c *cli) uncheck(in []string) error { return cmdCheck(in, false) }
