package main

import (
	"fmt"
	"io"
	"path/filepath"
)

// openTarget is a buffer o-md opens: a file that may not exist yet (a new,
// named buffer, written on its first change) or a scratch buffer under the
// data directory.
type openTarget struct {
	Path    string
	Scratch bool
	// Origin names where a buffer's first text came from when it was not
	// its own file ("stdin").
	Origin string
}

// record is what opening answers without a terminal: enough to name the
// buffer again, never the text.
func (t openTarget) record() map[string]any {
	out := map[string]any{"path": t.Path, "name": filepath.Base(t.Path), "scratch": t.Scratch, "saved": exists(t.Path)}
	if t.Origin != "" {
		out["origin"] = t.Origin
	}
	return out
}

// stdinWord is the path that means standard input.
const stdinWord = "-"

// newScratch is a new scratch buffer's target: nothing on disk until its
// first change.
func (s *Store) newScratch() openTarget {
	return openTarget{Path: newScratchPath(s.dataDir(), s.Now()), Scratch: true}
}

// openInput reads r into a new scratch buffer. Text that was read is
// written at once, so input is never lost; no input is an empty buffer.
func (s *Store) openInput(origin string, r io.Reader) (openTarget, error) {
	t := s.newScratch()
	t.Origin = origin
	if r == nil {
		return t, nil
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return t, fmt.Errorf("read %s: %w", origin, err)
	}
	if len(b) == 0 {
		return t, nil
	}
	return t, saveLazy(t.Path, string(b))
}

// Open is the buffer a path word names: "-" reads standard input into a new
// scratch buffer, an id or a path names a document (it need not exist yet),
// and "" is a new scratch buffer.
func (s *Store) Open(word string) (openTarget, error) {
	switch word {
	case "":
		return s.newScratch(), nil
	case stdinWord:
		return s.openInput("stdin", s.Stdin)
	}
	path, err := s.Resolve(word)
	return openTarget{Path: path}, err
}

// Reopen is the newest scratch buffer; with none, a new one.
func (s *Store) Reopen() (openTarget, error) {
	files, err := scratchFiles(s.dataDir())
	if err != nil {
		return openTarget{}, err
	}
	if len(files) == 0 {
		return s.newScratch(), nil
	}
	return openTarget{Path: files[0].Path, Scratch: true}, nil
}

// ScratchRows are the scratch buffers as document rows, newest first.
func (s *Store) ScratchRows() ([]docRow, error) {
	dir := s.dataDir()
	files, err := scratchFiles(dir)
	if err != nil {
		return nil, err
	}
	rows := make([]docRow, 0, len(files))
	for _, f := range files {
		if row, err := s.rawRow(scratchDir(dir), f.Path); err == nil {
			rows = append(rows, row)
		}
	}
	return rows, s.state.identify(rows)
}
