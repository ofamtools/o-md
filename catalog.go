package main

import (
	"strings"
	"time"

	"ofam.dev/ochazuke/core"
)

// The catalog protocol (matomeru's ext package): a host runs
//
//	o-md catalog          a Manifest: the md.document schema and the commands
//	o-md query [TEXT]     {"items": [record...], "total": n}, read-only
//
// and never writes to o-md; what the owner changes on a record in the host
// is kept there as a shadow record.

// manifestDoc is `o-md catalog`: the wire shape of ext.Manifest.
type manifestDoc struct {
	Name     string             `json:"name"`
	Version  string             `json:"version,omitempty"`
	Schemas  []schemaDoc        `json:"schemas,omitempty"`
	Commands []core.CommandSpec `json:"commands,omitempty"`
	Bindings []core.Binding     `json:"bindings,omitempty"`
}

// schemaDoc is the wire shape of data.Schema.
type schemaDoc struct {
	Kind           string           `json:"kind"`
	Title          string           `json:"title"`
	Plural         string           `json:"plural"`
	Fields         []core.ParamSpec `json:"fields"`
	DefaultColumns []string         `json:"defaultColumns,omitempty"`
	SummaryField   string           `json:"summaryField,omitempty"`
	UniqueFields   []string         `json:"uniqueFields,omitempty"`
}

// recordDoc is the wire shape of data.Record.
type recordDoc struct {
	Kind            string          `json:"kind"`
	ID              string          `json:"id"`
	Fields          map[string]any  `json:"fields"`
	ReadOnly        map[string]bool `json:"readOnly,omitempty"`
	ArchiveStatus   string          `json:"archiveStatus"`
	StarStatus      string          `json:"starStatus"`
	ChangeSetNumber int64           `json:"changeSetNumber"`
	CreatedAt       time.Time       `json:"createdAt"`
	UpdatedAt       time.Time       `json:"updatedAt"`
}

// queryResult is `o-md query`.
type queryResult struct {
	Items []recordDoc `json:"items"`
	Total int         `json:"total"`
}

func docFields() []core.ParamSpec {
	f := func(name string, t core.ParamType, desc string) core.ParamSpec {
		return core.ParamSpec{Name: name, Type: t, Description: desc}
	}
	return []core.ParamSpec{
		f("title", core.ParamString, "The first heading, else the file name"),
		f("path", core.ParamPath, "The document file"),
		f("root", core.ParamPath, "The docs root or project directory it lies under"),
		f("folder", core.ParamString, "Its directory under the root (. at the top)"),
		f("modified", core.ParamString, "When the file last changed (RFC 3339)"),
		f("archived", core.ParamBool, "Whether it lies under ROOT/.archive"),
		f("open_tasks", core.ParamInt, "Unchecked checklist items"),
		f("open_notes", core.ParamInt, "Unresolved notes"),
	}
}

// docCommands are the md.document verbs a host may run through the CLI.
func docCommands() []core.CommandSpec {
	doc := core.ParamSpec{Name: "id", Type: core.ParamRef, Required: true, RefKinds: []string{docKind}, Description: "The document's stable id or its path"}
	str := func(name string, req bool, desc string) core.ParamSpec {
		return core.ParamSpec{Name: name, Type: core.ParamString, Required: req, Description: desc}
	}
	cmd := func(verb, cli, desc string, params ...core.ParamSpec) core.CommandSpec {
		return core.CommandSpec{ID: docKind + "." + verb, Description: desc, Params: params, Tags: []string{Namespace}, Meta: map[string]any{"cli": "o-md " + cli}}
	}
	return []core.CommandSpec{
		cmd("list", "list --format json", "List the Markdown files under the docs roots and project directories",
			core.ParamSpec{Name: "root", Type: core.ParamPath, Description: "Another root to walk"},
			core.ParamSpec{Name: "archived", Type: core.ParamBool, Description: "Only archived documents"}),
		cmd("show", "show", "Print the document's Markdown", doc),
		cmd("create", "new", "Create NAME.md in a docs root, never over a file", str("name", false, "The file name (.md is added)"),
			core.ParamSpec{Name: "root", Type: core.ParamPath, Description: "The directory (default: the first docs root)"}),
		cmd("rename", "rename", "Rename (a name) or move (a path) the file; never overwrites", doc, str("to", true, "New name or path")),
		cmd("archive", "archive", "Move the document under ROOT/.archive", doc),
		cmd("restore", "restore", "Bring the document back from .archive or the system trash", doc),
		cmd("trash", "trash", "Move the document to the system trash", doc),
		cmd("notes", "notes", "The document's notes as JSON Lines (or --format prompt)", doc),
		cmd("check", "check", "Check the first checklist item holding ITEM", doc, str("item", true, "Text of the item")),
		cmd("uncheck", "uncheck", "Uncheck the first checklist item holding ITEM", doc, str("item", true, "Text of the item")),
		cmd("render", "render", "Render the document as a standalone HTML page (printed, or written to OUT)", doc,
			core.ParamSpec{Name: "out", Type: core.ParamPath, Description: "The HTML file to write (default: print the page)"},
			str("title", false, "The page title (default: the first heading)")),
		cmd("open", "open", "Render the document and open it in the web viewer", doc,
			core.ParamSpec{Name: "no-render", Type: core.ParamBool, Description: "Open the named file as it is (an already rendered page)"},
			core.ParamSpec{Name: "static", Type: core.ParamBool, Description: "Always render a static page; do not reuse the mtm daemon's live page"},
			str("title", false, "The page title (default: the first heading)")),
	}
}

// manifest is the catalog o-md prints.
func manifest() manifestDoc {
	return manifestDoc{
		Name:    "o-md",
		Version: Version,
		Schemas: []schemaDoc{{
			Kind: docKind, Title: "Document", Plural: "Documents",
			Fields:         docFields(),
			DefaultColumns: []string{"title", "folder", "modified", "open_tasks", "open_notes"},
			SummaryField:   "title",
			UniqueFields:   []string{"path"},
		}},
		Commands: docCommands(),
	}
}

// record is row as a catalog record: every field is the tool's, so all of
// them are read-only to a host.
func record(row docRow) recordDoc {
	mod, _ := time.Parse(time.RFC3339Nano, row.Modified)
	fields := map[string]any{
		"title": row.Title, "path": row.Path, "root": row.Root, "folder": row.Folder,
		"modified": row.Modified, "archived": row.Archived, "open_tasks": row.OpenTasks, "open_notes": row.OpenNotes,
	}
	ro := make(map[string]bool, len(fields))
	for k := range fields {
		ro[k] = true
	}
	status := "active"
	if row.Archived {
		status = "archived"
	}
	return recordDoc{Kind: docKind, ID: row.ID, Fields: fields, ReadOnly: ro, ArchiveStatus: status, StarStatus: "unstarred", CreatedAt: mod, UpdatedAt: mod}
}

// queryDocs lists the documents whose title, path or folder holds text
// (case-insensitive; "" is all) as records.
func queryDocs(st *Store, text string, archived bool) (queryResult, error) {
	rows, err := st.List("", archived)
	if err != nil {
		return queryResult{}, err
	}
	q := strings.ToLower(strings.TrimSpace(text))
	res := queryResult{Items: []recordDoc{}}
	for _, r := range rows {
		if q != "" && !strings.Contains(strings.ToLower(r.Title+"\x00"+r.Path+"\x00"+r.Folder), q) {
			continue
		}
		res.Items = append(res.Items, record(r))
	}
	res.Total = len(res.Items)
	return res, nil
}
