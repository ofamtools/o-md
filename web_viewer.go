package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The web viewer is two verbs that compose: render writes a document as a
// standalone HTML page (render.go), and open shows a file in the browser.
// `o-md open DOC` is both; `o-md open --no-render FILE` is only the second,
// so `o-md open --no-render "$(o-md render DOC --out page.html)"` is the
// same pipeline by hand. When the running mtm daemon already serves the
// document's live page, open shows that instead and writes nothing.

// useDaemonSetting (default true) lets open reuse the mtm daemon's page;
// $O_MD_STATIC and --static turn it off for one environment or one run.
const useDaemonSetting = "web.useDaemon"

// daemonTimeout bounds the daemon lookup, so open is never slow without one.
const daemonTimeout = 500 * time.Millisecond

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

// open shows a document in the web viewer and prints what it opened: the
// mtm daemon's URL for the document when the daemon serves it, else the
// document's rendered page, or with --no-render the named file as it is
// (a page render already wrote).
func (c *cli) open(in []string) error {
	a, err := parseArgs(in, "no-render", "static")
	if err != nil {
		return err
	}
	word, err := a.file("open")
	if err != nil {
		return err
	}
	view := c.rendered
	switch {
	case a.has("no-render"):
		view = c.existing
	case !a.has("static") && word != stdinWord && c.useDaemon():
		view = c.live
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

// useDaemon reports whether open may ask the mtm daemon for a live page:
// there is a lookup, and neither web.useDaemon nor $O_MD_STATIC says no.
func (c *cli) useDaemon() bool {
	if c.daemonURL == nil || c.static {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(c.st.getenv("O_MD_STATIC"))) {
	case "", "0", "false", "no", "off":
		return true
	}
	return false
}

// live is the mtm daemon's URL for the document word names; with no
// daemon serving it, the rendered page.
func (c *cli) live(word, title string) (string, error) {
	if path, err := c.st.Resolve(word); err == nil && exists(path) {
		if url, ok := c.daemonURL(path); ok {
			return url, nil
		}
	}
	return c.rendered(word, title)
}

// mtmDaemonWebURL asks mtm for the running daemon's URL of the file at
// absPath (`mtm web url`, which asks the daemon's socket). No mtm, no
// daemon, a slow answer or anything that is not a URL is "none".
func mtmDaemonWebURL(absPath string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), daemonTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, mtm(), "web", "url", absPath)
	cmd.WaitDelay = daemonTimeout
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	url := strings.TrimSpace(string(out))
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", false
	}
	return url, true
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
