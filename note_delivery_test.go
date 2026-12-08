package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/o-md/internal/mdtext"
)

func TestSendUsesConfiguredReceiptDirectoryAndDryRunIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "plan.md")
	metadata := filepath.Join(dir, "selected-data")
	source := "- task\n  > **owner** 2026-12-08: please inspect\n"
	if err := os.WriteFile(doc, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(dir, "mtm")
	script := "#!/bin/sh\ncase \"$1 $2\" in\n 'agent scan') echo '{\"agents\":[]}' ;;\n 'msg send') exit 0 ;;\n *) exit 5 ;;\nesac\n"
	if err := os.WriteFile(fake, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("O_MD_MTM", fake)
	t.Setenv("MTM_PANE_ID", "")
	t.Setenv("TUIOS_PANE_ID", "")
	var out bytes.Buffer
	if err := cmdSendAt([]string{doc, "--dry-run"}, &out, metadata); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(metadata); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry run wrote metadata: %v", err)
	}
	data, _ := os.ReadFile(doc)
	if string(data) != source {
		t.Fatal("dry run changed Markdown")
	}
	if !strings.Contains(out.String(), "please inspect") {
		t.Fatal("dry run omitted prompt")
	}
	if err := cmdSendAt([]string{doc, "--pane", "test-pane"}, &out, metadata); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(metadata, "delivery-receipts.json")); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(doc)
	if !mdtext.Notes(string(data))[0].Sent {
		t.Fatal("note not marked")
	}
}
func TestNoteJSONKeepsDocumentedWireKeys(t *testing.T) {
	note := mdtext.Notes("- [ ] task\n  > **owner** 2026-12-08: note\n")[0]
	data, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err = json.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	if wire["id"] == nil || wire["checked"] != false || wire["item_line"] != float64(1) {
		t.Fatalf("note wire=%s", data)
	}
	if _, ok := wire["i_d"]; ok {
		t.Fatal("ID key changed")
	}
}
