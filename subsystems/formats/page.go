package formats

import (
	"bytes"
	"html/template"
)

// Page is the data supplied to the universal HTML template renderer.
type Page struct{ Source, Directory, Title, Styles, Template string }
type MarkdownPage struct{ page Page }

func NewMarkdownPage(page Page) MarkdownPage { return MarkdownPage{page: page} }
func (p MarkdownPage) Render() (string, error) {
	body, err := engine{}.render(p.page.Source, p.page.Directory)
	if err != nil {
		return "", err
	}
	tmpl, err := template.New("page").Parse(p.page.Template)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	err = tmpl.Execute(&out, map[string]any{"Title": p.page.Title, "CSS": template.CSS(p.page.Styles), "Body": template.HTML(body)})
	return out.String(), err
}
