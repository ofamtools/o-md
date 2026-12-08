package main

import (
	"ofam.dev/o-md/subsystems/documents"
	"path/filepath"
	"strings"
)

// Path rules for documents: where an archived document lies, where a
// rename or an archive move puts one. They are pure, so the store, the
// TUI and the tests agree on every destination before anything moves.

// archiveRoot is the root of a path under ROOT/.archive (in is true), else
// fallback.
func archiveRoot(path, fallback string) (root string, in bool) {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if filepath.Base(dir) == ".archive" {
			return filepath.Dir(dir), true
		}
	}
	return fallback, false
}

// renamedPath is where a rename to `to` puts path: a bare name stays in
// the directory, a path (absolute, ~, or with a separator) is used as it
// is; .md is added when there is no extension.
func renamedPath(path, to string) string {
	dest := filepath.Join(filepath.Dir(path), to)
	if p, err := expand(to); err == nil && (filepath.IsAbs(to) || to[0] == '~' || containsSep(to)) {
		dest = p
	}
	if filepath.Ext(dest) == "" {
		dest += ".md"
	}
	return dest
}

func containsSep(s string) bool { return strings.ContainsRune(s, filepath.Separator) }

// archivedPath is where an archive move puts path under root: into
// ROOT/.archive keeping its relative path, or with restore back out.
func archivedPath(path, root string, restore bool) string {
	_, in := archiveRoot(path, root)
	from, to := root, filepath.Join(root, ".archive")
	if restore && in {
		from, to = to, from
	}
	rel, err := filepath.Rel(from, path)
	if err != nil {
		rel = filepath.Base(path)
	}
	return filepath.Join(to, rel)
}

// editorCommand is the argv that edits path: $VISUAL, else $EDITOR, else vi.
func editorCommand(getenv func(string) string, path string) ([]string, error) {
	editor := getenv("VISUAL")
	if editor == "" {
		editor = getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	argv, err := editorWords(editor)
	if err != nil {
		return nil, err
	}
	return append(argv, path), nil
}

// editorWords splits an editor command into argv, never through a shell:
// quotes and escapes group words, while dollar signs, substitutions and
// operators remain literal text.
func editorWords(text string) ([]string, error) {
	var out []string
	var b strings.Builder
	var quote rune
	escaped, started := false, false
	for _, ch := range text {
		switch {
		case escaped:
			b.WriteRune(ch)
			escaped, started = false, true
		case ch == '\\' && quote != '\'':
			escaped, started = true, true
		case quote != 0:
			if ch == quote {
				quote = 0
			} else {
				b.WriteRune(ch)
			}
			started = true
		case ch == '\'' || ch == '"':
			quote, started = ch, true
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			if started {
				out = append(out, b.String())
				b.Reset()
				started = false
			}
		default:
			b.WriteRune(ch)
			started = true
		}
	}
	if escaped || quote != 0 {
		return nil, errUnterminated
	}
	if started {
		out = append(out, b.String())
	}
	if len(out) == 0 || out[0] == "" {
		return nil, errEmptyEditor
	}
	return out, nil
}

type editorErr string

func (e editorErr) Error() string { return string(e) }

const (
	errUnterminated = editorErr("unterminated quote or escape in editor command")
	errEmptyEditor  = editorErr("empty editor command")
)

// isDir reports whether path is a directory.
func isDir(path string) bool {
	info, err := documents.NewFiles().Stat(path)
	return err == nil && info.IsDir()
}
