package formats

import "ofam.dev/o-md/subsystems/values"

type Formats struct{}

func New() Formats                                  { return Formats{} }
func (Formats) Parse(source string) values.Markdown { return engine{}.parse(source) }
func Parse(source string) values.Markdown           { return New().Parse(source) }
func (Formats) Render(page Page) (string, error)    { return NewMarkdownPage(page).Render() }
func Render(page Page) (string, error)              { return New().Render(page) }
