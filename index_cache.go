package main

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"ofam.dev/o-md/internal/mdtext"
	"ofam.dev/o-md/subsystems/documents"
	"ofam.dev/ochazuke/core"
)

// fileStamp identifies a file's observed version on disk without reading its
// contents. Any change in modification time or byte size invalidates the
// cached content summary for that path.
type fileStamp struct {
	ModTime int64 `json:"mod_time"`
	Size    int64 `json:"size"`
}

// docSummary holds the content-derived fields extracted lazily from a Markdown
// file and cached by (path, modTime, size).
type docSummary struct {
	Stamp     fileStamp `json:"stamp"`
	Title     string    `json:"title"`
	OpenTasks int       `json:"open_tasks"`
	OpenNotes int       `json:"open_notes"`
}

// indexCache caches content-derived document summaries in memory and, when a
// cache directory is configured, persists them to index-cache.json outside the
// metadata directory so reads remain strictly observational.
type indexCache struct {
	mu      sync.RWMutex
	dirFn   func() string
	loaded  bool
	dirty   bool
	entries map[string]docSummary
}

func newIndexCache(dirFn func() string) *indexCache {
	return &indexCache{dirFn: dirFn, entries: map[string]docSummary{}}
}

func (c *indexCache) filePath() string {
	if c.dirFn == nil {
		return ""
	}
	dir := strings.TrimSpace(c.dirFn())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "index-cache.json")
}

func (c *indexCache) ensureLoaded() {
	c.mu.RLock()
	loaded := c.loaded
	c.mu.RUnlock()
	if loaded {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded {
		return
	}
	c.loaded = true
	p := c.filePath()
	if p == "" {
		return
	}
	b, err := documents.NewFiles().Read(p)
	if err != nil || len(b) == 0 {
		return
	}
	var disk map[string]docSummary
	if err := json.Unmarshal(b, &disk); err != nil {
		return
	}
	for k, v := range disk {
		if _, exists := c.entries[k]; !exists {
			c.entries[k] = v
		}
	}
}

func (c *indexCache) get(path string, stamp fileStamp) (docSummary, bool) {
	c.ensureLoaded()
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.entries[path]
	if !ok || s.Stamp != stamp {
		return docSummary{}, false
	}
	return s, true
}

func (c *indexCache) put(path string, s docSummary) {
	c.ensureLoaded()
	c.mu.Lock()
	defer c.mu.Unlock()
	if cur, ok := c.entries[path]; ok && cur == s {
		return
	}
	c.entries[path] = s
	c.dirty = true
}

func (c *indexCache) save() error {
	p := c.filePath()
	if p == "" {
		return nil
	}
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return nil
	}
	snapshot := maps.Clone(c.entries)
	c.dirty = false
	c.mu.Unlock()

	b, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return documents.NewFiles().Write(p, b)
}

// cacheDir is $XDG_CACHE_HOME/o-md, else os.UserCacheDir()/o-md.
func cacheDir() string {
	if x := os.Getenv("XDG_CACHE_HOME"); x != "" {
		return filepath.Join(x, "o-md")
	}
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "o-md")
	}
	return ""
}

// filenameTitle derives an instant initial display title from a file's path
// with zero file-content I/O.
func filenameTitle(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// docTitle returns the first Markdown heading's text (outside leading YAML
// frontmatter), else the frontmatter title field, else the file name without
// its extension.
func docTitle(src, path string) string {
	lines := strings.Split(src, "\n")
	start := 0
	fmTitle := ""
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			t := strings.TrimSpace(lines[i])
			if t == "---" || t == "..." {
				start = i + 1
				break
			}
			if fmTitle == "" {
				if key, val, ok := strings.Cut(t, ":"); ok && strings.EqualFold(strings.TrimSpace(key), "title") {
					v := strings.TrimSpace(val)
					if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
						v = v[1 : len(v)-1]
					}
					fmTitle = strings.TrimSpace(v)
				}
			}
		}
	}
	for _, line := range lines[start:] {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") {
			if h := strings.TrimSpace(strings.TrimLeft(t, "#")); h != "" {
				return h
			}
		}
	}
	if fmTitle != "" {
		return fmTitle
	}
	return filenameTitle(path)
}

func summarizeMarkdown(path, src string, stamp fileStamp) docSummary {
	tasks := 0
	for _, t := range mdtext.Tasks(src) {
		if !t.Checked {
			tasks++
		}
	}
	return docSummary{
		Stamp:     stamp,
		Title:     docTitle(src, path),
		OpenTasks: tasks,
		OpenNotes: len(openNotes(mdtext.Notes(src), false)),
	}
}

type relationIndex struct {
	all  []Relation
	byID map[string][]int
}

func newRelationIndex(all []Relation) relationIndex {
	idx := relationIndex{all: all, byID: make(map[string][]int, len(all)*2)}
	for i, r := range all {
		for _, ep := range []string{r.From, r.To, r.FormerFrom, r.FormerTo} {
			if ep != "" {
				idx.byID[ep] = append(idx.byID[ep], i)
			}
		}
	}
	return idx
}

func (idx relationIndex) matching(id, path string) []Relation {
	if len(idx.all) == 0 {
		return []Relation{}
	}
	a := idx.byID[id]
	var b []int
	if path != "" && path != id {
		b = idx.byID[path]
	}
	if len(a) == 0 && len(b) == 0 {
		return []Relation{}
	}
	seen := make(map[int]bool, len(a)+len(b))
	out := make([]Relation, 0, len(a)+len(b))
	for _, i := range a {
		if !seen[i] {
			seen[i] = true
			out = append(out, idx.all[i])
		}
	}
	for _, i := range b {
		if !seen[i] {
			seen[i] = true
			out = append(out, idx.all[i])
		}
	}
	return out
}

func propertyDefaultSources() map[string]string {
	return catalogValue[map[string]string]("property-default-sources")
}

func defaultsForPropertiesWith(values, defaults map[string]any, sources map[string]string) map[string]any {
	out := maps.Clone(defaults)
	if out == nil {
		out = map[string]any{}
	}
	for target, source := range sources {
		if value, ok := values[source]; ok {
			out[target] = value
		}
	}
	maps.Copy(out, values)
	return out
}

func applySummaryToProps(p map[string]any, sum docSummary, stored map[string]any) {
	if stored == nil || stored["title"] == nil {
		p["title"] = sum.Title
	}
	if stored == nil || stored["open_tasks"] == nil {
		p["open_tasks"] = sum.OpenTasks
	}
	if stored == nil || stored["open_notes"] == nil {
		p["open_notes"] = sum.OpenNotes
	}
}

func applySummaryToRow(row *docRow, sum docSummary, stored map[string]any) bool {
	changed := false
	if (stored == nil || stored["title"] == nil) && row.Title != sum.Title {
		row.Title = sum.Title
		changed = true
	}
	if (stored == nil || stored["open_tasks"] == nil) && row.OpenTasks != sum.OpenTasks {
		row.OpenTasks = sum.OpenTasks
		changed = true
	}
	if (stored == nil || stored["open_notes"] == nil) && row.OpenNotes != sum.OpenNotes {
		row.OpenNotes = sum.OpenNotes
		changed = true
	}
	return changed
}

const hydrateBatchSize = 64

// ensureRoots materializes base-directory discovery when a single-file session
// transitions into list/workspace operations.
func (env *Env) ensureRoots(a *App) []core.Effect {
	if !a.RootsDeferred {
		return nil
	}
	a.RootsDeferred = false
	env.reload(a, a.ReaderPath)
	if env.BackgroundHydrate {
		return env.scheduleHydrate(a)
	}
	return nil
}

func (a App) hasUnhydrated() bool {
	for _, r := range a.Docs {
		if !a.Hydrated[r.Path] {
			return true
		}
	}
	return false
}

// hydrateVisible reads content summaries only for rows currently visible in
// the list viewport (plus the focused row) so large base directories stay fast.
func (env *Env) hydrateVisible(a *App) {
	if len(a.Docs) == 0 {
		return
	}
	items := a.List.Items()
	if len(items) == 0 {
		return
	}
	pageSize := a.List.PageSize
	if pageSize <= 0 {
		pageSize = 32
	}
	start := max(0, a.List.Offset)
	if a.List.SelectedIdx >= 0 && a.List.SelectedIdx < start {
		start = a.List.SelectedIdx
	}
	end := min(len(items), start+pageSize+4)

	var pending []string
	seen := map[string]bool{}
	collect := func(idx int) {
		if idx < 0 || idx >= len(items) || items[idx].Header {
			return
		}
		id := items[idx].Row.ID
		if seen[id] {
			return
		}
		seen[id] = true
		pending = append(pending, id)
	}
	for i := start; i < end; i++ {
		collect(i)
	}
	collect(a.List.SelectedIdx)
	if len(pending) == 0 {
		return
	}

	byID := make(map[string]int, len(a.Docs))
	for i, r := range a.Docs {
		byID[r.ID] = i
	}
	summaries := map[string]docSummary{}
	for _, id := range pending {
		idx, ok := byID[id]
		if !ok {
			continue
		}
		p := a.Docs[idx].Path
		if a.Hydrated[p] {
			continue
		}
		if sum, _, err := env.St.hydrateSummary(p); err == nil {
			summaries[p] = sum
		}
	}
	if len(summaries) > 0 {
		applyHydratedSummaries(a, summaries)
	}
}

func (env *Env) hydrateAll(a *App) {
	summaries := map[string]docSummary{}
	for _, r := range a.Docs {
		if a.Hydrated[r.Path] {
			continue
		}
		if sum, _, err := env.St.hydrateSummary(r.Path); err == nil {
			summaries[r.Path] = sum
		}
	}
	if len(summaries) > 0 {
		applyHydratedSummaries(a, summaries)
	}
}

func applyHydratedSummaries(a *App, summaries map[string]docSummary) bool {
	if len(summaries) == 0 {
		return false
	}
	docs := slices.Clone(a.Docs)
	base := slices.Clone(a.base)
	hydrated := maps.Clone(a.Hydrated)
	if hydrated == nil {
		hydrated = map[string]bool{}
	}
	changed := false
	for i := range docs {
		sum, ok := summaries[docs[i].Path]
		if !ok {
			continue
		}
		hydrated[docs[i].Path] = true
		stored := a.StoredProps[docs[i].ID]
		if stored == nil {
			stored = a.StoredProps[docs[i].Path]
		}
		if !applySummaryToRow(&docs[i], sum, stored) {
			continue
		}
		changed = true
		cells := maps.Clone(base[i].Cells)
		cells[cellTitle] = docs[i].Title
		cells[cellTasks] = blankZero(docs[i].OpenTasks)
		cells[cellNotes] = blankZero(docs[i].OpenNotes)
		cells["open_tasks"] = docs[i].OpenTasks
		cells["open_notes"] = docs[i].OpenNotes
		base[i].Cells = cells
	}
	a.Docs = docs
	a.base = base
	a.Hydrated = hydrated
	if changed {
		a.reproject()
	}
	return changed
}

// scheduleHydrate queues one cancellable background batch of unhydrated files
// off the UI loop.
func (env *Env) scheduleHydrate(a *App) []core.Effect {
	if !env.LazyScan || a.RootsDeferred {
		return nil
	}
	paths := make([]string, 0, hydrateBatchSize)
	for _, r := range a.Docs {
		if !a.Hydrated[r.Path] {
			paths = append(paths, r.Path)
			if len(paths) >= hydrateBatchSize {
				break
			}
		}
	}
	if len(paths) == 0 {
		return nil
	}
	st := env.St
	return []core.Effect{core.AsyncEffect{
		Slot:    "hydrate",
		Command: "index.hydrate",
		Run: func(ctx context.Context) (any, error) {
			batch := make(map[string]docSummary, len(paths))
			for _, p := range paths {
				if ctx.Err() != nil {
					return batch, ctx.Err()
				}
				if sum, _, err := st.hydrateSummary(p); err == nil {
					batch[p] = sum
				}
			}
			return batch, nil
		},
	}}
}

func (env *Env) applyHydrateBatch(s core.State, a *App, c core.Command) (core.State, []core.Effect) {
	if batch, ok := c.Args["value"].(map[string]docSummary); ok && len(batch) > 0 {
		applyHydratedSummaries(a, batch)
	}
	next := env.scheduleHydrate(a)
	if len(next) == 0 {
		env.St.saveCache()
	}
	return s, next
}
