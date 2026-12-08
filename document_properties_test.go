package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestListAndRowDoNotCreateMetadata(t *testing.T) {
	st, root := testStore(t)
	path := filepath.Join(root, "observed.md")
	if err := os.WriteFile(path, []byte("# Observed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := st.List("", false)
	if err != nil || len(rows) != 1 || rows[0].ID != path {
		t.Fatalf("unregistered path ref: %v %v", rows, err)
	}
	if _, err = st.Row(path); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(st.Data); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read created metadata %v", err)
	}
}
func TestExplicitCountsOverrideObservations(t *testing.T) {
	st, root := testStore(t)
	body := "# Counts\n\n- [ ] Task\n"
	row, err := st.Create("counts", root, &body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.ApplyProperties(row.ID, map[string]any{"open_tasks": 42, "open_notes": 17, "custom": "kept", "kind": "research"}); err != nil {
		t.Fatal(err)
	}
	rows, err := st.List("", false)
	if err != nil || len(rows) != 1 || rows[0].OpenTasks != 42 || rows[0].OpenNotes != 17 {
		t.Fatalf("observation overwrote assignment: %v %v", rows, err)
	}
	props, err := st.Properties(row.ID)
	if err != nil || props["custom"] != "kept" || props["kind"] != "research" {
		t.Fatalf("ordinary property missing: %v %v", props, err)
	}
}
func TestCreateRollsBackWhenMetadataCommitFails(t *testing.T) {
	st, root := testStore(t)
	if err := os.MkdirAll(filepath.Join(st.Data, "documents.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Create("rollback", root, nil); err == nil {
		t.Fatal("expected metadata failure")
	}
	if _, err := os.Stat(filepath.Join(root, "rollback.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("creation leaked file: %v", err)
	}
}

func TestFullPropertyIDEditRekeysEveryRelationEndpoint(t *testing.T) {
	st, root := testStore(t)
	row, err := st.Create("rekey", root, nil)
	if err != nil {
		t.Fatal(err)
	}
	edges := []Relation{{Kind: "outgoing", From: row.ID, To: "task:one"}, {Kind: "incoming", From: "task:two", To: row.ID}, {Kind: "former-outgoing", FormerFrom: row.ID, To: "task:three"}, {Kind: "former-incoming", From: "task:four", FormerTo: row.ID}, {Kind: "path-alias", From: row.Path, To: "task:five"}}
	for _, edge := range edges {
		if err := st.PutRelation(edge); err != nil {
			t.Fatal(err)
		}
	}
	props, err := st.Properties(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(props["relations"].([]Relation)); got != len(edges) {
		t.Fatalf("full properties omitted former edges: %d", got)
	}
	props["id"] = "renamed-record"
	if _, err = st.ApplyProperties(row.ID, props); err != nil {
		t.Fatal(err)
	}
	got, err := st.Relations(nil)
	if err != nil || len(got) != len(edges) {
		t.Fatalf("rekey duplicated relations: %v %v", got, err)
	}
	for _, edge := range got {
		endpoints := []string{edge.From, edge.To, edge.FormerFrom, edge.FormerTo}
		found := false
		for _, endpoint := range endpoints {
			if endpoint == row.ID || endpoint == row.Path {
				t.Fatalf("stale endpoint: %+v", edge)
			}
			found = found || endpoint == "renamed-record"
		}
		if !found {
			t.Fatalf("new identity absent: %+v", edge)
		}
	}
}
