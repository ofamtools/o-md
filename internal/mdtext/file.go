package mdtext

import "ofam.dev/o-md/subsystems/documents"

func WriteFile(path, text string) error { return documents.NewFiles().Write(path, []byte(text)) }
