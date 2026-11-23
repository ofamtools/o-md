// Package mdtext is o-md's Markdown text model: the block elements of a
// source, its checklist items and its notes (a blockquote nested under a
// list item), and atomic file writes. Copied from ochazuke v1's markdown
// package (elements.go, notes.go, tasks.go, doc.go's writeAtomic) so the
// on-disk note and checklist formats stay byte-for-byte compatible.
package mdtext

import (
	"os"
	"path/filepath"
)

// WriteFile writes text to path atomically: a temporary file beside it,
// then a rename over it, keeping its permissions. A symlink is written
// through to its target.
func WriteFile(path, text string) error { return writeAtomic(path, []byte(text)) }

func writeAtomic(path string, data []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

func subtreeEnd(els []Element, i int) int {
	e := els[i]
	if !e.IsItem() {
		return i
	}
	j := i
	for j+1 < len(els) {
		n := els[j+1]
		if n.Root != e.Root || n.Root < 0 || n.Indent <= e.Indent && !(n.Kind == KindNote && n.Item == i) {
			break
		}
		j++
	}
	return j
}
