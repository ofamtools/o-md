package catalog

import (
	"errors"
	"io/fs"
	"ofam.dev/o-md/subsystems/values"
)

var instances values.Named[*Catalog]

func Register(name string, c *Catalog) { instances.Register(name, c) }
func Get(name string) (*Catalog, bool) { return instances.Get(name) }
func Remove(name string)               { instances.Remove(name) }
func Keys() []string                   { return instances.Keys() }
func isMissing(err error) bool         { return errors.Is(err, fs.ErrNotExist) }
