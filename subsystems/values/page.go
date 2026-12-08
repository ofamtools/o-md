package values

import "encoding/json"

type Pagination struct{ offset, capacity int }

func NewPagination(offset, capacity int) Pagination {
	if offset < 0 {
		offset = 0
	}
	if capacity < 0 {
		capacity = 0
	}
	return Pagination{offset, capacity}
}
func (p Pagination) Offset() int          { return p.offset }
func (p Pagination) Capacity() int        { return p.capacity }
func (p Pagination) NextPage() Pagination { return NewPagination(p.offset+p.capacity, p.capacity) }
func (p Pagination) PrevPage() Pagination { return NewPagination(p.offset-p.capacity, p.capacity) }
func (p Pagination) AtStart() bool        { return p.offset == 0 }

type Diagnostic struct{ path, message string }

func NewDiagnostic(path, message string) Diagnostic { return Diagnostic{path, message} }
func (d Diagnostic) Path() string                   { return d.path }
func (d Diagnostic) Message() string                { return d.message }
func (d Diagnostic) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"path": d.path, "message": d.message})
}

type Coverage struct {
	visited, failed, total int
	complete               bool
}

func NewCoverage(visited, failed, total int, complete bool) Coverage {
	return Coverage{visited, failed, total, complete}
}
func (c Coverage) Complete() bool   { return c.complete }
func (c Coverage) Visited() int     { return c.visited }
func (c Coverage) Failed() int      { return c.failed }
func (c Coverage) TotalItems() int  { return c.total }
func (c Coverage) TotalKnown() bool { return c.complete }
func (c Coverage) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"complete": c.complete, "visited": c.visited, "failed": c.failed, "totalItems": c.total, "totalKnown": c.complete})
}

type DataPage struct {
	records     []Record
	pagination  Pagination
	coverage    Coverage
	diagnostics []Diagnostic
	total       int
}

func NewDataPage(records []Record, page *Pagination, coverage Coverage, diagnostics []Diagnostic) DataPage {
	p := NewPagination(0, len(records))
	if page != nil {
		p = *page
	}
	start := min(p.Offset(), len(records))
	end := min(start+p.Capacity(), len(records))
	if page == nil {
		end = len(records)
	}
	return DataPage{records[start:end], p, coverage, append([]Diagnostic(nil), diagnostics...), len(records)}
}
func (p DataPage) Records() []Record         { return p.records }
func (p DataPage) ItemCount() int            { return len(p.records) }
func (p DataPage) TotalItems() int           { return p.total }
func (p DataPage) Capacity() int             { return p.pagination.Capacity() }
func (p DataPage) HasNext() bool             { return p.pagination.Offset()+len(p.records) < p.total }
func (p DataPage) HasPrev() bool             { return p.pagination.Offset() > 0 }
func (p DataPage) Coverage() Coverage        { return p.coverage }
func (p DataPage) Diagnostics() []Diagnostic { return append([]Diagnostic(nil), p.diagnostics...) }
func (p DataPage) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"items": p.records, "total": p.total, "itemCount": p.ItemCount(), "capacity": p.Capacity(), "hasNext": p.HasNext(), "hasPrev": p.HasPrev(), "coverage": p.coverage, "diagnostics": p.diagnostics})
}
