package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ofam.dev/o-md/subsystems/documents"
	"ofam.dev/o-md/subsystems/values"
)

// The document store: the Markdown files under the docs roots and the
// project directories, their stable identities (documents.json under the
// data directory) and every filesystem change o-md makes to them. It has no
// UI and no framework coupling; the TUI, the CLI and the catalog query all
// read and change documents through it.

const (
	// docKind is the record kind o-md declares in its catalog.
	docKind = Namespace + ".document"
	// rootsSetting names the directories the document list walks.
	rootsSetting = "docs.roots"
)

// docRow is one document as listed: its identity, where it lies and what
// is open in it.
type docRow struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Path      string `json:"path"`
	Root      string `json:"root"`
	Folder    string `json:"folder"` // the directory under its root ("." at the top)
	Modified  string `json:"modified"`
	Archived  bool   `json:"archived"`
	OpenTasks int    `json:"open_tasks"`
	OpenNotes int    `json:"open_notes"`
}

// Store reads and changes documents. The zero value is not usable; use
// newStore.
type Store struct {
	// Roots are docs.roots from settings (nil: defaultRoots). $O_MD_ROOTS
	// overrides them.
	Roots []string
	// HideArchived leaves documents under ROOT/.archive out of listings.
	HideArchived bool
	// Data is the data directory ("" : dataDir("")).
	Data string
	// CacheDir is the optional directory for persistent content-summary cache
	// files ("" keeps the cache in memory only so reads never touch disk).
	CacheDir string
	// Now is the clock (names of new documents and scratch buffers).
	Now func() time.Time
	// Trash moves a file to the system trash (tests replace it).
	Trash func(string) error
	// Stdin is read by the "-" path word.
	Stdin io.Reader
	// Env reads the environment (tests replace it).
	Env func(string) (string, bool)
	// FromTrash finds a trashed file in the system trash ("" : not there).
	FromTrash func(string) string

	state    *documentState
	cache    *indexCache
	readFile func(string) (string, error)
}

func newStore() *Store {
	s := &Store{HideArchived: true, Now: time.Now, Trash: systemTrash, Env: os.LookupEnv, FromTrash: inSystemTrash, readFile: readText}
	s.state = &documentState{dir: s.dataDir}
	s.cache = newIndexCache(func() string { return s.CacheDir })
	return s
}

func (s *Store) indexCache() *indexCache {
	if s.cache == nil {
		s.cache = newIndexCache(func() string { return s.CacheDir })
	}
	return s.cache
}

func (s *Store) readDoc(path string) (string, error) {
	if s.readFile != nil {
		return s.readFile(path)
	}
	return readText(path)
}

func (s *Store) saveCache() {
	if s.cache != nil {
		_ = s.cache.save()
	}
}

func (s *Store) recordContent(path, src string) (docSummary, error) {
	info, err := documents.NewFiles().Stat(path)
	if err != nil {
		return docSummary{}, err
	}
	stamp := fileStamp{ModTime: info.ModTime().UnixNano(), Size: info.Size()}
	sum := summarizeMarkdown(path, src, stamp)
	s.indexCache().put(path, sum)
	return sum, nil
}

func (s *Store) getenv(name string) string {
	v, _ := s.Env(name)
	return v
}

// dataDir is the data directory the store keeps identities and scratch
// buffers in.
func (s *Store) dataDir() string {
	if s.Data != "" {
		return s.Data
	}
	return dataDir("")
}

// roots are the directories the list walks: $O_MD_ROOTS, else docs.roots;
// then extra.
func (s *Store) roots(extra string) []string {
	var raw []string
	if env, ok := s.Env("O_MD_ROOTS"); ok {
		raw = splitList(env)
	} else if s.Roots != nil {
		raw = slices.Clone(s.Roots)
	} else {
		if roots, ok := defaultSettings[rootsSetting].([]any); ok {
			for _, root := range roots {
				if text, ok := root.(string); ok {
					raw = append(raw, text)
				}
			}
		}
	}
	raw = append(raw, splitList(extra)...)
	var out []string
	for _, r := range raw {
		if p, err := expand(r); err == nil && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// projectDirs are the host's project directories ($MTM_PROJECT_DIRS).
func (s *Store) projectDirs() []string {
	var out []string
	for _, d := range splitList(s.getenv("MTM_PROJECT_DIRS")) {
		if p, err := expand(d); err == nil && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == os.PathListSeparator || r == ',' }) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// expand makes path absolute, with a leading ~ as the home directory.
func expand(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	return filepath.Abs(path)
}

// tilde writes a path under the home directory with ~.
func tilde(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if path == home {
			return "~"
		}
		if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			return "~/" + rest
		}
	}
	return path
}

// List is every root's Markdown files (recursively; extra adds roots),
// every project directory's top-level *.md and docs/**/*.md, newest first.
// archivedOnly lists only the archived ones; withArchived includes them
// (HideArchived off includes them too).
func (s *Store) List(extra string, archivedOnly bool) ([]docRow, error) {
	return s.docRows(extra, archivedOnly, archivedOnly || !s.HideArchived)
}

func (s *Store) docRows(extra string, archivedOnly, withArchived bool) ([]docRow, error) {
	page, err := s.page(extra, archivedOnly, withArchived, nil)
	if err != nil {
		return nil, err
	}
	rows := make([]docRow, 0, page.ItemCount())
	for _, r := range page.Records() {
		rows = append(rows, rowFromRecord(docRow{}, r))
	}
	return rows, nil
}
func (s *Store) Page(extra string, archivedOnly bool, p *values.Pagination) (values.DataPage, error) {
	return s.page(extra, archivedOnly, archivedOnly || !s.HideArchived, p)
}
func (s *Store) page(extra string, archivedOnly, withArchived bool, p *values.Pagination) (values.DataPage, error) {
	page, _, err := s.pageIndexed(extra, archivedOnly, withArchived, p)
	return page, err
}

func (s *Store) pageIndexed(extra string, archivedOnly, withArchived bool, p *values.Pagination) (values.DataPage, map[string]bool, error) {
	q := values.Query{Roots: s.roots(extra), Projects: s.projectDirs(), ArchivedOnly: archivedOnly, WithArchived: withArchived}
	hydrated := map[string]bool{}
	collection := documents.NewCollection(s.state.backend(), q, func(root, path string) (values.Record, error) {
		row, ok, err := s.statRow(root, path)
		if err != nil {
			return values.Record{}, err
		}
		if ok {
			hydrated[path] = true
		}
		return values.NewRecord(docKind, row.ID, rowProperties(row)), nil
	})
	collection.Discover()
	return collection.Page(p), hydrated, nil
}

// statRow builds a document row from filesystem metadata and the (path,
// modTime, size) summary cache without reading file contents on cache misses.
func (s *Store) statRow(root, path string) (docRow, bool, error) {
	info, err := documents.NewFiles().Stat(path)
	if err != nil {
		return docRow{}, false, err
	}
	stamp := fileStamp{ModTime: info.ModTime().UnixNano(), Size: info.Size()}
	modified := info.ModTime().UTC().Format(time.RFC3339Nano)
	row := docRow{ID: path, Title: filenameTitle(path), Path: path, Root: root, Modified: modified}
	_, row.Archived = archiveRoot(path, root)
	base := root
	if row.Archived {
		base = filepath.Join(root, ".archive")
	}
	if r, err := filepath.Rel(base, filepath.Dir(path)); err == nil && !strings.HasPrefix(r, "..") {
		row.Folder = r
	} else {
		row.Folder = filepath.Dir(path)
	}
	if sum, ok := s.indexCache().get(path, stamp); ok {
		row.Title = sum.Title
		row.OpenTasks = sum.OpenTasks
		row.OpenNotes = sum.OpenNotes
		return row, true, nil
	}
	return row, false, nil
}

// hydrateSummary returns the content summary for path from the cache when
// (modTime, size) matches, otherwise reads the file once and caches it.
func (s *Store) hydrateSummary(path string) (docSummary, bool, error) {
	info, err := documents.NewFiles().Stat(path)
	if err != nil {
		return docSummary{}, false, err
	}
	stamp := fileStamp{ModTime: info.ModTime().UnixNano(), Size: info.Size()}
	if sum, ok := s.indexCache().get(path, stamp); ok {
		return sum, true, nil
	}
	src, err := s.readDoc(path)
	if err != nil {
		return docSummary{}, false, err
	}
	sum := summarizeMarkdown(path, src, stamp)
	s.indexCache().put(path, sum)
	return sum, false, nil
}

// storedOverrides reads persisted metadata records once so lazy hydration
// never overwrites explicit property assignments saved in documents.json.
func (s *Store) storedOverrides() map[string]map[string]any {
	out := map[string]map[string]any{}
	page, err := s.state.backend().Query(values.Query{}, nil)
	if err != nil {
		return out
	}
	for _, r := range page.Records() {
		props := r.Properties()
		out[r.ID()] = props
		if p, ok := props["path"].(string); ok && p != "" {
			out[p] = props
		}
	}
	return out
}

// rawRow is the hydrated row of the file at path under root, without an identity.
func (s *Store) rawRow(root, path string) (docRow, error) {
	row, hydrated, err := s.statRow(root, path)
	if err != nil {
		return docRow{}, err
	}
	if !hydrated {
		sum, _, err := s.hydrateSummary(path)
		if err != nil {
			return docRow{}, err
		}
		row.Title = sum.Title
		row.OpenTasks = sum.OpenTasks
		row.OpenNotes = sum.OpenNotes
	}
	return row, nil
}

// Row is the identified row of the document at path.
func (s *Store) Row(path string) (docRow, error) {
	row, err := s.rawRow(s.rootOf(path), path)
	if err != nil {
		return row, err
	}
	rows := []docRow{row}
	if err := s.state.observe(rows); err != nil {
		return docRow{}, err
	}
	return rows[0], nil
}

// Resolve is the path a document reference names: a stable id (md-…) or a
// path (~ is the home directory).
func (s *Store) Resolve(ref string) (string, error) {
	if strings.TrimSpace(ref) == "" {
		return "", errors.New("name a document: an id or a path")
	}
	return s.state.path(ref)
}

// rootOf is the root a path lies under (its .archive included), else its
// directory.
func (s *Store) rootOf(path string) string {
	if root, in := archiveRoot(path, ""); in {
		return root
	}
	for _, r := range append(s.roots(""), s.projectDirs()...) {
		if strings.HasPrefix(path, r+string(filepath.Separator)) {
			return r
		}
	}
	return filepath.Dir(path)
}

// Create makes a new document NAME.md in root (the first docs root when
// empty), never over an existing file: NAME-2.md, NAME-3.md, ... are tried.
// Its text is content, else "# NAME".
func (s *Store) Create(name, root string, content *string) (docRow, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "untitled-" + s.Now().Format("20060102-150405")
	}
	if strings.ContainsRune(name, filepath.Separator) {
		return docRow{}, fmt.Errorf("name %q: a name, not a path (pass root for the directory)", name)
	}
	if root == "" {
		roots := s.roots("")
		if len(roots) == 0 {
			return docRow{}, errors.New("no docs root: pass root or set " + rootsSetting)
		}
		root = roots[0]
	}
	dir, err := expand(root)
	if err != nil {
		return docRow{}, err
	}
	base := strings.TrimSuffix(name, ".md")
	text := "# " + base + "\n"
	if content != nil {
		text = *content
	}
	if err := documents.NewFiles().Mkdir(dir, 0o755); err != nil {
		return docRow{}, err
	}
	path := filepath.Join(dir, base+".md")
	for n := 2; ; n++ {
		err = writeNewDocument(path, text)
		if errors.Is(err, os.ErrExist) {
			path = filepath.Join(dir, fmt.Sprintf("%s-%d.md", base, n))
			continue
		}
		if err != nil {
			return docRow{}, err
		}
		row, err := s.rawRow(s.rootOf(path), path)
		if err != nil {
			return docRow{}, errors.Join(err, documents.NewFiles().Remove(path))
		}
		r, err := s.state.backend().Apply(values.Change{Operation: "adopt", Ref: path, Rollback: func() error { return documents.NewFiles().Remove(path) }})
		return rowFromRecord(row, r), err
	}

}

// Rename moves the document at path: a bare name stays in its directory,
// a path (with a separator or ~) moves it; .md is added when to has no
// extension. It never overwrites a file.
func (s *Store) Rename(path, to string) (docRow, error) {
	to = strings.TrimSpace(to)
	if to == "" {
		return docRow{}, errors.New("rename needs a new name or path")
	}
	dest := renamedPath(path, to)
	if dest == path {
		return s.Row(path)
	}
	if err := documents.NewFiles().Mkdir(filepath.Dir(dest), 0o755); err != nil {
		return docRow{}, err
	}
	if err := s.state.move(path, dest); err != nil {
		return docRow{}, err
	}
	return s.Row(dest)
}

// Archive moves a document to ROOT/.archive (keeping its relative path),
// or with restore back; a move that is already done answers the row.
func (s *Store) Archive(path string, restore bool) (docRow, error) {
	root, in := archiveRoot(path, s.rootOf(path))
	if restore && !in {
		return docRow{}, errors.New("restore needs a document under .archive")
	}
	if !restore && in {
		return s.Row(path)
	}
	return s.Rename(path, archivedPath(path, root, restore))
}

// TrashDoc moves the document to the system trash and marks its identity
// trashed (documents.json keeps the record, so restore can bring it back).
func (s *Store) TrashDoc(path string) error {
	if err := s.Trash(path); err != nil {
		return err
	}
	return s.state.markTrashed(path)
}

// Trashed lists the documents o-md moved to the system trash.
func (s *Store) Trashed() ([]trashedDoc, error) {
	return s.state.trashed()
}

// Restore brings a trashed document (by id or old path) back to its old
// path: moved back out of the system trash when it is still there, else
// written with text. It never overwrites a file.
func (s *Store) Restore(ref, text string) (string, error) {
	id := ref
	if !strings.HasPrefix(ref, "md-") {
		list, err := s.Trashed()
		if err != nil {
			return "", err
		}
		p, _ := expand(ref)
		for _, t := range list {
			if t.Path == p {
				id = t.ID
			}
		}
	}
	find := s.FromTrash
	if find == nil {
		find = func(string) string { return "" }
	}
	return s.state.restore(id, text, find)
}
