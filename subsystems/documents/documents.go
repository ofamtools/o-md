package documents

import "ofam.dev/o-md/subsystems/values"

type Documents struct{ engine *engine }

func New(directory string) *Documents                                  { return &Documents{engine: newEngine(directory)} }
func (d *Documents) Open(ref string) (values.Record, error)            { return d.engine.open(ref) }
func (d *Documents) Apply(change values.Change) (values.Record, error) { return d.engine.apply(change) }
func (d *Documents) Query(query values.Query, page *values.Pagination) (values.DataPage, error) {
	return d.engine.query(query, page)
}
