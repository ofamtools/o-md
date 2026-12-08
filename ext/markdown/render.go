package markdown

import (
	"bytes"
	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gparser "github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"net/url"
	"path"
	"path/filepath"
)

var webMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.DefinitionList, extension.Footnote),
	goldmark.WithParserOptions(gparser.WithAutoHeadingID()),
)

func Render(source, dir string) (string, error) {
	src := []byte(source)
	root := webMarkdown.Parser().Parse(text.NewReader(src))
	err := gast.Walk(root, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if entering {
			switch n := n.(type) {
			case *gast.Link:
				n.Destination = []byte(resolveDest(dir, string(n.Destination)))
			case *gast.Image:
				n.Destination = []byte(resolveDest(dir, string(n.Destination)))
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
	return body.String(), nil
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
