package main

import (
	"fmt"
	"ofam.dev/o-md/subsystems/catalog"
	"ofam.dev/o-md/subsystems/documents"
)

var vocabulary = builtinCatalog()

func builtinCatalog() *catalog.Catalog {
	c, err := catalog.New("", nil)
	if err != nil {
		panic(err)
	}
	catalog.Register("default", c)
	return c
}
func catalogValue[T any](name string) T {
	var out T
	if err := vocabulary.Load(name, &out); err != nil {
		panic(fmt.Sprintf("catalog %s: %v", name, err))
	}
	return out
}

func catalogEntry[T any](c *catalog.Catalog, name string) T {
	var out T
	if err := c.Load(name, &out); err != nil {
		panic(fmt.Sprintf("catalog %s: %v", name, err))
	}
	return out
}
func runtimeCatalog(dir string) (*catalog.Catalog, error) {
	return catalog.New(dir, documents.NewFiles())
}

var unusedMotions = catalogValue[[]string]("unused-motions")
