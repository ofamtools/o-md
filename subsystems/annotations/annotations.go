package annotations

import "ofam.dev/o-md/subsystems/values"

type Annotations struct{}

func New() Annotations { return Annotations{} }
func (Annotations) Inspect(source values.Markdown) values.Markdown {
	return NewNoteThread(source).Inspect()
}
func (Annotations) Apply(source values.Markdown, change values.Annotation) (values.AnnotationEdit, error) {
	return NewNoteThread(source).Apply(change)
}
func Inspect(source values.Markdown) values.Markdown { return New().Inspect(source) }
func Apply(source values.Markdown, change values.Annotation) (values.AnnotationEdit, error) {
	return New().Apply(source, change)
}
