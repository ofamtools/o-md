// Package catalog loads built-in and user vocabulary through the same JSON pipeline.
package catalog

// Catalog owns a set of JSON documents and an optional persistence port.
type Catalog struct{ engine *engine }

func (c *Catalog) Load(name string, into any) error     { return c.engine.decode(name, into) }
func (c *Catalog) Resolve(name string) ([]byte, bool)   { return c.engine.resolve(name) }
func (c *Catalog) Apply(name string, data []byte) error { return c.engine.apply(name, data) }
