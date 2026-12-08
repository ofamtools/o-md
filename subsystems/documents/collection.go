package documents

import (
	"errors"
	"io/fs"
	"ofam.dev/o-md/subsystems/values"
	"path/filepath"
	"slices"
	"strings"
)

type Observer func(root, path string) (values.Record, error)
type Collection struct {
	documents   *Documents
	query       values.Query
	observe     Observer
	records     []values.Record
	diagnostics []values.Diagnostic
	seen        map[string]bool
	visited     int
	metadata    map[string]values.Record
}

func NewCollection(d *Documents, q values.Query, observe Observer) *Collection {
	return &Collection{documents: d, query: q, observe: observe, seen: map[string]bool{}}
}
func (c *Collection) add(root, path string) {
	if c.seen[path] {
		return
	}
	c.seen[path] = true
	c.visited++
	r, err := c.observe(root, path)
	if err != nil {
		c.failure(path, err)
		return
	}
	stored, ok := c.metadata[path]
	if !ok {
		stored = values.NewRecord(r.Kind(), r.ID(), nil)
	}
	props := r.Properties()
	for k, v := range stored.Properties() {
		if v != nil {
			props[k] = v
		}
	}
	c.records = append(c.records, values.NewRecord(stored.Kind(), stored.ID(), props))
}
func (c *Collection) failure(path string, err error) {
	c.diagnostics = append(c.diagnostics, values.NewDiagnostic(path, err.Error()))
}
func (c *Collection) walk(root, dir string, optional bool) {
	err := NewFiles().Walk(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if !optional || path != dir || !errors.Is(err, fs.ErrNotExist) {
				c.failure(path, err)
			}
			return nil
		}
		if entry.IsDir() {
			if path != dir && skipDirectory(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if markdownName(entry.Name()) {
			c.add(root, path)
		}
		return nil
	})
	if err != nil {
		c.failure(dir, err)
	}
}
func skipDirectory(name string) bool { return strings.HasPrefix(name, ".") || name == "node_modules" }
func markdownName(name string) bool {
	return !strings.HasPrefix(name, ".") && strings.HasSuffix(strings.ToLower(name), ".md")
}
func (c *Collection) roots() {
	for _, root := range c.query.Roots {
		if c.query.ArchivedOnly && !c.present(root) {
			continue
		}
		if !c.query.ArchivedOnly {
			c.walk(root, root, false)
		}
		if c.query.WithArchived {
			c.walk(root, filepath.Join(root, ".archive"), true)
		}
	}
}
func (c *Collection) projects() {
	for _, root := range c.query.Projects {
		if c.query.ArchivedOnly && !c.present(root) {
			continue
		}
		if !c.query.ArchivedOnly {
			c.top(root)
			c.walk(root, filepath.Join(root, "docs"), true)
		}
		if c.query.WithArchived {
			c.walk(root, filepath.Join(root, ".archive"), true)
		}
	}
}
func (c *Collection) top(root string) {
	entries, err := NewFiles().ReadDir(root)
	if err != nil {
		c.failure(root, err)
		return
	}
	for _, e := range entries {
		if !e.IsDir() && markdownName(e.Name()) {
			c.add(root, filepath.Join(root, e.Name()))
		}
	}
}
func (c *Collection) Discover() {
	c.records = nil
	c.diagnostics = nil
	c.seen = map[string]bool{}
	c.visited = 0
	c.metadata = map[string]values.Record{}
	metadata, err := c.documents.Query(values.Query{}, nil)
	if err != nil {
		c.failure("documents.json", err)
		return
	}
	for _, r := range metadata.Records() {
		if path, ok := r.Value("path").(string); ok {
			c.metadata[path] = r
		}
	}
	c.roots()
	c.projects()
	c.filter()
	slices.SortStableFunc(c.records, recordOrder)
}
func recordOrder(a, b values.Record) int {
	am, _ := a.Value("modified").(string)
	bm, _ := b.Value("modified").(string)
	if n := strings.Compare(bm, am); n != 0 {
		return n
	}
	ap, _ := a.Value("path").(string)
	bp, _ := b.Value("path").(string)
	return strings.Compare(ap, bp)
}
func (c *Collection) filter() {
	q := strings.ToLower(strings.TrimSpace(c.query.Text))
	if q == "" {
		return
	}
	c.records = slices.DeleteFunc(c.records, func(r values.Record) bool {
		for _, v := range r.Properties() {
			if text, ok := v.(string); ok && strings.Contains(strings.ToLower(text), q) {
				return false
			}
		}
		return true
	})
}
func (c *Collection) Page(page *values.Pagination) values.DataPage {
	return values.NewDataPage(c.records, page, values.NewCoverage(c.visited, len(c.diagnostics), len(c.records), len(c.diagnostics) == 0), c.diagnostics)
}
func (e *engine) query(q values.Query, page *values.Pagination) (values.DataPage, error) {
	if len(q.Roots) == 0 && len(q.Projects) == 0 {
		records, err := e.records()
		return values.NewDataPage(records, page, values.NewCoverage(len(records), 0, len(records), err == nil), nil), err
	}
	d := New(e.directory)
	c := NewCollection(d, q, observeFile)
	c.Discover()
	return c.Page(page), nil
}
func observeFile(root, path string) (values.Record, error) {
	b, err := NewFiles().Read(path)
	if err != nil {
		return values.Record{}, err
	}
	title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			title = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
			break
		}
	}
	return values.NewRecord("md.document", path, map[string]any{"path": path, "root": root, "title": title}), nil
}

func (c *Collection) present(path string) bool {
	_, err := NewFiles().Stat(path)
	if err != nil {
		c.failure(path, err)
		return false
	}
	return true
}
