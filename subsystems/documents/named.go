package documents

import "ofam.dev/o-md/subsystems/values"

var instances values.Named[*Documents]

func Register(name string, d *Documents) { instances.Register(name, d) }
func Get(name string) (*Documents, bool) { return instances.Get(name) }
func Remove(name string) bool            { return instances.Remove(name) }
func Keys() []string                     { return instances.Keys() }

func defaultEntry() *Documents {
	entry, ok := Get("default")
	if !ok {
		entry = New("")
		Register("default", entry)
	}
	return entry
}
func Query(query values.Query, page *values.Pagination) (values.DataPage, error) {
	return defaultEntry().Query(query, page)
}
func Open(ref string) (values.Record, error)            { return defaultEntry().Open(ref) }
func Apply(change values.Change) (values.Record, error) { return defaultEntry().Apply(change) }
