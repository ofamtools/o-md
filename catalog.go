package main

import (
	"fmt"
	"strings"
	"time"

	"ofam.dev/o-md/subsystems/values"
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
	Kind            string         `json:"kind"`
	ID              string         `json:"id"`
	Fields          map[string]any `json:"fields"`
	ArchiveStatus   string         `json:"archiveStatus"`
	StarStatus      string         `json:"starStatus"`
	ChangeSetNumber int64          `json:"changeSetNumber"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
}

// queryResult is `o-md query`.
type queryResult struct {
	Items       []recordDoc         `json:"items"`
	Total       int                 `json:"total"`
	Coverage    values.Coverage     `json:"coverage"`
	Diagnostics []values.Diagnostic `json:"diagnostics"`
	Capacity    int                 `json:"capacity"`
	HasNext     bool                `json:"hasNext"`
	HasPrev     bool                `json:"hasPrev"`
}

func docFields() []core.ParamSpec     { return manifest().Schemas[0].Fields }
func docCommands() []core.CommandSpec { return manifest().Commands }
func manifest() manifestDoc {
	m := catalogValue[manifestDoc]("manifest")
	m.Version = Version
	return m
}

// record projects the document into the universal editable property schema.
func record(row docRow) recordDoc {
	mod, _ := time.Parse(time.RFC3339Nano, row.Modified)
	fields := map[string]any{
		"title": row.Title, "path": row.Path, "root": row.Root, "folder": row.Folder,
		"modified": row.Modified, "archived": row.Archived, "open_tasks": row.OpenTasks, "open_notes": row.OpenNotes,
	}
	status := "active"
	if row.Archived {
		status = "archived"
	}
	return recordDoc{Kind: docKind, ID: row.ID, Fields: fields, ArchiveStatus: status, StarStatus: "unstarred", CreatedAt: mod, UpdatedAt: mod}
}

// queryDocs lists the documents whose title, path or folder holds text
// (case-insensitive; "" is all) as records.
func queryDocs(st *Store, text string, archived bool) (queryResult, error) {
	return queryDocsPage(st, text, archived, nil)
}
func queryDocsPage(st *Store, text string, archived bool, page *values.Pagination) (queryResult, error) {
	collected, hydrated, err := st.pageIndexed("", archived, archived || !st.HideArchived, nil)
	if err != nil {
		return queryResult{}, err
	}
	allRels, err := st.Relations(nil)
	if err != nil {
		return queryResult{}, err
	}
	relIdx := newRelationIndex(allRels)
	overrides := st.storedOverrides()
	defaults := propertyDefaults()
	sources := propertyDefaultSources()
	q := strings.ToLower(strings.TrimSpace(text))
	hydrateProps := func(id, path string, p map[string]any) {
		if path == "" || hydrated[path] {
			return
		}
		sum, _, err := st.hydrateSummary(path)
		if err != nil {
			return
		}
		hydrated[path] = true
		stored := overrides[id]
		if stored == nil {
			stored = overrides[path]
		}
		applySummaryToProps(p, sum, stored)
	}
	var records []values.Record
	for _, r := range collected.Records() {
		p := defaultsForPropertiesWith(r.Properties(), defaults, sources)
		p["id"] = r.ID()
		path, _ := p["path"].(string)
		p["relations"] = relIdx.matching(r.ID(), path)
		if q != "" {
			if !strings.Contains(strings.ToLower(fmt.Sprint(p)), q) {
				if !hydrated[path] {
					hydrateProps(r.ID(), path, p)
				}
				if !strings.Contains(strings.ToLower(fmt.Sprint(p)), q) {
					continue
				}
			}
			hydrateProps(r.ID(), path, p)
		}
		records = append(records, values.NewRecord(r.Kind(), r.ID(), p))
	}
	window := values.NewDataPage(records, page, collected.Coverage(), collected.Diagnostics())
	hydrateWindow := q != "" || page != nil || len(window.Records()) <= 64
	result := queryResult{Items: []recordDoc{}, Total: window.TotalItems(), Coverage: window.Coverage(), Diagnostics: window.Diagnostics(), Capacity: window.Capacity(), HasNext: window.HasNext(), HasPrev: window.HasPrev()}
	for _, rec := range window.Records() {
		p := rec.Properties()
		if hydrateWindow {
			path, _ := p["path"].(string)
			hydrateProps(rec.ID(), path, p)
		}
		created, _ := time.Parse(time.RFC3339Nano, fmt.Sprint(p["createdAt"]))
		updated, _ := time.Parse(time.RFC3339Nano, fmt.Sprint(p["updatedAt"]))
		result.Items = append(result.Items, recordDoc{Kind: rec.Kind(), ID: rec.ID(), Fields: p, ArchiveStatus: fmt.Sprint(p["archiveStatus"]), StarStatus: fmt.Sprint(p["starStatus"]), CreatedAt: created, UpdatedAt: updated})
	}
	st.saveCache()
	return result, nil
}
