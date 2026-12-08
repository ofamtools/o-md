package main

import (
	"ofam.dev/o-md/subsystems/delivery"
)

// systemClipboard is a copy function for the first clipboard tool on PATH
// (pbcopy, wl-copy, xclip, xsel), or nil when there is none. Copies run off
// the loop (copyText), so a slow tool never stalls keys.
func systemClipboard() func(string) error {
	for _, tool := range [][]string{{"pbcopy"}, {"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}} {
		path, err := delivery.FindProgram(tool[0])
		if err != nil {
			continue
		}
		args := tool[1:]
		return func(text string) error {
			return delivery.ProcessInput(path, text, args...)
		}
	}
	return nil
}
