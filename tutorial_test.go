package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/ochazuke/tutorial"
)

func TestTutorialSpec(t *testing.T) {
	specPath := defaultTutorialSpec
	spec, err := tutorial.LoadSpec(specPath)
	if err != nil {
		t.Fatalf("LoadSpec(%q): %v", specPath, err)
	}
	if spec.Tool != "o-md" {
		t.Fatalf("spec.Tool = %q, want o-md", spec.Tool)
	}
	if len(spec.Sections) < 5 {
		t.Fatalf("expected at least 5 tutorial sections, got %d", len(spec.Sections))
	}

	// Snapshot fixture directory before running to verify it stays untouched.
	fixtureDir, err := resolveFixtureDir(specPath, spec)
	if err != nil {
		t.Fatalf("resolveFixtureDir: %v", err)
	}
	beforeFiles := snapshotDir(t, fixtureDir)

	res, _, err := runTutorialSpec(specPath)
	if err != nil {
		t.Fatalf("runTutorialSpec(%q): %v", specPath, err)
	}
	if len(res.Sections) != len(spec.Sections) {
		t.Fatalf("captured sections = %d, want %d", len(res.Sections), len(spec.Sections))
	}

	bindings := defaultBindings()

	htmlDoc := tutorial.RenderHTML(res, tutorial.HTMLOptions{
		VideoPath:  "o-md.mp4",
		IncludeTOC: true,
	})
	for _, want := range []string{
		"<!DOCTYPE html>",
		spec.Title,
		"o-md.mp4",
		"Browse, Filter, and Sort Documents",
		"markdown.toc.toggle",
		"help.open",
		"<pre class=\"term\">",
	} {
		if !strings.Contains(htmlDoc, want) {
			t.Errorf("RenderHTML missing %q", want)
		}
	}

	tape := tutorial.RenderTape(spec, bindings, tutorial.TapeOptions{
		OutputMP4: "o-md.mp4",
		Theme:     spec.Theme,
	})
	for _, want := range []string{
		"Output o-md.mp4",
		"Set Shell \"bash\"",
		"o-md docs/tutorials/fixtures",
		"Type \"/\"",
		"Type \"t\"",
		"Type \"?\"",
	} {
		if !strings.Contains(tape, want) {
			t.Errorf("RenderTape missing %q", want)
		}
	}

	srt := tutorial.RenderSRT(spec)
	if !strings.Contains(srt, "00:00:00,000 -->") || !strings.Contains(srt, "Architecture Overview") {
		t.Errorf("RenderSRT output unexpected:\n%s", srt[:min(len(srt), 400)])
	}

	// Exercise the CLI subcommand `o-md tutorial build` into a temp output dir.
	outDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run([]string{"tutorial", "build", "--spec", specPath, "--out", outDir}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("o-md tutorial build exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	for _, name := range []string{"index.html", "o-md.tape", "o-md.srt", "tutorial-data.json"} {
		info, err := os.Stat(filepath.Join(outDir, name))
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty %s in %s: err=%v", name, outDir, err)
		}
	}

	// Confirm the checked-in fixture directory was not modified.
	afterFiles := snapshotDir(t, fixtureDir)
	if len(beforeFiles) != len(afterFiles) {
		t.Fatalf("fixture file count changed: before=%v after=%v", beforeFiles, afterFiles)
	}
	for k, v := range beforeFiles {
		if afterFiles[k] != v {
			t.Fatalf("fixture file %q changed during tutorial run", k)
		}
	}
}

func snapshotDir(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshotDir(%q): %v", root, err)
	}
	return out
}
