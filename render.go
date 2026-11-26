package main

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/url"
	"path"
	"path/filepath"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Rendering a document for the web viewer is pure: Markdown text in, one
// standalone HTML page out. Reading the document, writing the page and
// starting a browser are web_viewer.go's.

//go:embed assets/viewer.css
var viewerCSS string

//go:embed assets/viewer.html
var viewerPage string

var viewerTemplate = template.Must(template.New("viewer").Parse(viewerPage))

// webMarkdown reads the same Markdown the reader shows (GFM and definition
// lists), with an id on every heading so a link to a section works. Raw
// HTML in the source is left out.
var webMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.DefinitionList, extension.Footnote),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

// webDoc is a Markdown document as the web viewer renders it.
type webDoc struct {
	Text string
	// Name is the file's name ("stdin" for standard input): the title when
	// nothing else names one.
	Name string
	// Dir is the directory the document's relative links and images are
	// read from ("" leaves them as written).
	Dir string
	// Title overrides the page title ("" is the first heading, else Name).
	Title string
}

func (d webDoc) title() string {
	if d.Title != "" {
		return d.Title
	}
	return docTitle(d.Text, d.Name)
}

// renderHTML is d as one standalone HTML page: the styles are inline and
// relative links are absolute, so the page reads the same wherever it is
// written.
func renderHTML(d webDoc) (string, error) {
	src := []byte(d.Text)
	root := webMarkdown.Parser().Parse(text.NewReader(src))
	err := gast.Walk(root, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if entering {
			switch n := n.(type) {
			case *gast.Link:
				n.Destination = []byte(resolveDest(d.Dir, string(n.Destination)))
			case *gast.Image:
				n.Destination = []byte(resolveDest(d.Dir, string(n.Destination)))
			}
		}
		return gast.WalkContinue, nil
	})
	if err != nil {
		return "", err
	}
	var body bytes.Buffer
	if err := webMarkdown.Renderer().Render(&body, src, root); err != nil {
		return "", err
	}
	var page bytes.Buffer
	err = viewerTemplate.Execute(&page, struct {
		Title string
		CSS   template.CSS
		Body  template.HTML
	}{d.title(), template.CSS(viewerCSS), template.HTML(body.String())})
	return page.String(), err
}

// resolveDest is a link or image destination with a relative file path made
// absolute under dir. A URL, an absolute path and a link into the page
// itself stay as written.
func resolveDest(dir, dest string) string {
	u, err := url.Parse(dest)
	if err != nil || dir == "" || u.Scheme != "" || u.Host != "" || u.Path == "" || path.IsAbs(u.Path) {
		return dest
	}
	u.Path, u.RawPath = path.Join(filepath.ToSlash(dir), u.Path), ""
	return u.String()
}
