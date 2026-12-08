package main

import (
	_ "embed"
	"ofam.dev/o-md/subsystems/formats"
)

//go:embed assets/viewer.css
var viewerCSS string

//go:embed assets/viewer.html
var viewerPage string

type webDoc struct{ Text, Name, Dir, Title string }

func (d webDoc) title() string {
	if d.Title != "" {
		return d.Title
	}
	return docTitle(d.Text, d.Name)
}
func renderHTML(d webDoc) (string, error) {
	return formats.Render(formats.Page{Source: d.Text, Directory: d.Dir, Title: d.title(), Styles: viewerCSS, Template: viewerPage})
}
