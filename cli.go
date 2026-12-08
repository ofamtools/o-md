package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"ofam.dev/o-md/subsystems/values"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The command line: each subcommand is one atomic verb over the store.
// Flags may come anywhere after the subcommand (parseArgs); --data DIR
// works before or after it.

// subcommands maps each word to its runner and one usage line.
type cliDefinition struct {
	Name    string   `json:"name"`
	Action  string   `json:"action"`
	Usage   string   `json:"usage"`
	Args    string   `json:"args"`
	Summary string   `json:"summary"`
	Aliases []string `json:"aliases"`
}

var cliDefinitions = catalogValue[[]cliDefinition]("cli")

type subcommand struct {
	run   func(*cli, []string) error
	usage string
}

var subcommands = buildSubcommands()
var subcommandOrder = commandOrder()

func buildSubcommands() map[string]subcommand {
	atoms := cliAtoms()
	out := map[string]subcommand{}
	for _, d := range cliDefinitions {
		out[d.Name] = subcommand{atoms[d.Action], d.Usage}
	}
	return out
}
func commandOrder() []string {
	var out []string
	for _, d := range cliDefinitions {
		out = append(out, d.Name)
	}
	return out
}
func cliAtoms() map[string]func(*cli, []string) error {
	return map[string]func(*cli, []string) error{
		"archive":    (*cli).archive,
		"catalog":    (*cli).catalog,
		"check":      (*cli).check,
		"create":     (*cli).create,
		"list":       (*cli).list,
		"note":       (*cli).note,
		"notes":      (*cli).notes,
		"open":       (*cli).open,
		"properties": (*cli).properties,
		"query":      (*cli).query,
		"relate":     (*cli).relate,
		"relations":  (*cli).relations,
		"rename":     (*cli).rename,
		"render":     (*cli).render,
		"restore":    (*cli).restore,
		"scratch":    (*cli).scratch,
		"send":       (*cli).send,
		"show":       (*cli).show,
		"trash":      (*cli).trash,
		"uncheck":    (*cli).uncheck,
		"unrelate":   (*cli).unrelate,
	}
}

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
		properties, err := c.st.Properties(row.ID)
		if err != nil {
			return err
		}
		return writeJSON(c.stdout, defaultsForProperties(properties))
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
func (c *cli) send(in []string) error    { return cmdSendAt(in, c.stdout, c.st.dataDir()) }
func (c *cli) catalog(in []string) error { return writeJSON(c.stdout, manifest()) }

func (c *cli) query(in []string) error {
	a, err := parseArgs(in, "archived")
	if err != nil {
		return err
	}
	page, err := paginationArgs(a)
	if err != nil {
		return err
	}
	res, err := queryDocsPage(c.st, strings.Join(a.pos, " "), a.has("archived"), page)
	if err != nil {
		return err
	}
	return writeJSON(c.stdout, res)
}

func (c *cli) check(in []string) error   { return cmdCheck(in, true) }
func (c *cli) uncheck(in []string) error { return cmdCheck(in, false) }

func paginationArgs(a args) (*values.Pagination, error) {
	if a.flags["offset"] == "" && a.flags["limit"] == "" {
		return nil, nil
	}
	offset, limit := 0, 100
	if text := a.flags["offset"]; text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			return nil, err
		}
		offset = n
	}
	if text := a.flags["limit"]; text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			return nil, err
		}
		limit = n
	}
	page := values.NewPagination(offset, limit)
	return &page, nil
}
