package main

import "ofam.dev/o-md/subsystems/documents"

func writeNewDocument(path, text string) error { return documents.NewFiles().New(path, []byte(text)) }
func moveDocument(from, to string) error       { return documents.NewFiles().Move(from, to) }
