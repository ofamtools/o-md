package values

// Annotation describes a requested text transition.
type Annotation struct {
	Operation string
	ID        string
	Item      string
	Author    string
	Date      string
	Text      string
}

type AnnotationEdit struct {
	source string
	offset int
}

func NewAnnotationEdit(source string, offset int) AnnotationEdit {
	return AnnotationEdit{source: source, offset: offset}
}
func (v AnnotationEdit) Source() string { return v.source }
func (v AnnotationEdit) Offset() int    { return v.offset }
