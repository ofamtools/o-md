package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// The web viewer is two verbs that compose: render writes a document as a
// standalone HTML page (render.go), and open shows a file in the browser.
// `o-md open DOC` is both; `o-md open --no-render FILE` is only the second,
// so `o-md open --no-render "$(o-md render DOC --out page.html)"` is the
// same pipeline by hand.

// webDoc reads the document word names: "-" is standard input, anything
// else an id or a path.
func (c *cli) webDoc(word, title string) (webDoc, error) {
	if word == stdinWord {
		b, err := io.ReadAll(c.stdin)
		return webDoc{Text: string(b), Name: "stdin", Title: title}, err
	}
	path, err := c.st.Resolve(word)
	if err != nil {
		return webDoc{}, err
	}
	src, err := readText(path)
	return webDoc{Text: src, Name: filepath.Base(path), Dir: filepath.Dir(path), Title: title}, err
}

// renderedPath is where open keeps d's page: one file per document under
// the data directory, written again each time, so a reopened document
// replaces its page instead of leaving a new one.
func (s *Store) renderedPath(d webDoc) string {
	sum := sha256.Sum256([]byte(filepath.Join(d.Dir, d.Name)))
	stem := strings.TrimSuffix(d.Name, filepath.Ext(d.Name))
	return filepath.Join(s.dataDir(), "rendered", stem+"-"+hex.EncodeToString(sum[:4])+".html")
}

// page renders the document word names.
func (c *cli) page(word, title string) (webDoc, string, error) {
	d, err := c.webDoc(word, title)
	if err != nil {
		return d, "", err
	}
	html, err := renderHTML(d)
	return d, html, err
}

// render prints the page, or with --out FILE writes it there and prints
// the file's path.
func (c *cli) render(in []string) error {
	a, err := parseArgs(in)
	if err != nil {
		return err
	}
	word, err := a.file("render")
	if err != nil {
		return err
	}
	_, html, err := c.page(word, a.flags["title"])
	if err != nil {
		return err
	}
	out := a.flags["out"]
	if out == "" || out == stdinWord {
		_, err = io.WriteString(c.stdout, html)
		return err
	}
	if out, err = expand(out); err != nil {
		return err
	}
	if err := saveLazy(out, html); err != nil {
		return err
	}
	_, err = fmt.Fprintln(c.stdout, out)
	return err
}

// open shows a document in the web viewer and prints the path it opened:
// the document's rendered page, or with --no-render the named file as it
// is (a page render already wrote).
func (c *cli) open(in []string) error {
	a, err := parseArgs(in, "no-render")
	if err != nil {
		return err
	}
	word, err := a.file("open")
	if err != nil {
		return err
	}
	view := c.rendered
	if a.has("no-render") {
		view = c.existing
	}
	target, err := view(word, a.flags["title"])
	if err != nil {
		return err
	}
	if err := c.browse(target); err != nil {
		return err
	}
	_, err = fmt.Fprintln(c.stdout, target)
	return err
}

// rendered writes the page of the document word names under the data
// directory and answers its path.
func (c *cli) rendered(word, title string) (string, error) {
	d, html, err := c.page(word, title)
	if err != nil {
		return "", err
	}
	path := c.st.renderedPath(d)
	return path, saveLazy(path, html)
}

// existing is the file word names, which must be there; it has its own
// title.
func (c *cli) existing(word, _ string) (string, error) {
	path, err := c.st.Resolve(word)
	if err != nil {
		return "", err
	}
	_, err = os.Stat(path)
	return path, err
}

// browseRun is the process boundary: it starts the viewer and does not
// wait for it. Tests replace it and never start a real browser.
var browseRun = func(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("web viewer: %w", err)
	}
	return cmd.Process.Release()
}

func systemBrowse(target string) error {
	argv, err := browserCommand(runtime.GOOS, os.Getenv, target)
	if err != nil {
		return err
	}
	return browseRun(argv[0], argv[1:]...)
}

// browserCommand is the argv that shows target: $BROWSER, else the
// platform's opener.
func browserCommand(platform string, getenv func(string) string, target string) ([]string, error) {
	if b := strings.TrimSpace(getenv("BROWSER")); b != "" {
		words, err := editorWords(b)
		if err != nil {
			return nil, fmt.Errorf("$BROWSER: %w", err)
		}
		return append(words, target), nil
	}
	switch platform {
	case "darwin":
		return []string{"open", target}, nil
	case "linux":
		return []string{"xdg-open", target}, nil
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", target}, nil
	}
	return nil, fmt.Errorf("no web viewer known on %s; set $BROWSER", platform)
}
