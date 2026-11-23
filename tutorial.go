package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/tutorial"
)

const (
	defaultTutorialSpec = "docs/tutorials/o-md.json"
	defaultTutorialOut  = "docs/tutorials/out"
)

// omdTutorialDriver implements tutorial.Driver over o-md's headless tea.Shell.
type omdTutorialDriver struct {
	drv *driver
}

func (d *omdTutorialDriver) SendKey(key string) error {
	if key == "" {
		return nil
	}
	if key == " " {
		d.drv.send(keyMsg("space"))
		return nil
	}
	if isSingleKeyToken(key) {
		d.drv.send(tutorialKeyMsg(key))
		return nil
	}
	d.drv.typeText(key)
	return nil
}

func (d *omdTutorialDriver) RenderANSI() string {
	return d.drv.sh.View().Content
}

func (d *omdTutorialDriver) RenderPlain() string {
	return plain(d.drv.sh.View().Content)
}

func isSingleKeyToken(key string) bool {
	if utf8.RuneCountInString(key) == 1 {
		return true
	}
	lower := strings.ToLower(key)
	switch lower {
	case "enter", "return", "esc", "escape", "tab", "backtab", "shift+tab",
		"backspace", "delete", "del", "space",
		"up", "down", "left", "right",
		"home", "end", "pgup", "pageup", "pgdown", "pgdn", "pagedown":
		return true
	}
	for _, p := range []string{"ctrl+", "alt+", "shift+"} {
		if strings.HasPrefix(lower, p) && len(lower) > len(p) {
			return true
		}
	}
	return false
}

func tutorialKeyMsg(key string) tea.KeyPressMsg {
	switch strings.ToLower(key) {
	case "return":
		return keyMsg("enter")
	case "escape":
		return keyMsg("esc")
	case "backtab":
		return keyMsg("shift+tab")
	case "pageup":
		return keyMsg("pgup")
	case "pagedown", "pgdn":
		return keyMsg("pgdown")
	case "del", "delete":
		return tea.KeyPressMsg{Code: tea.KeyDelete}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	default:
		return keyMsg(key)
	}
}

// resolveFixtureDir locates the fixture directory for a tutorial spec.
func resolveFixtureDir(specPath string, spec tutorial.Spec) (string, error) {
	var candidates []string
	fields := strings.Fields(spec.Command)
	if len(fields) >= 2 {
		arg := fields[len(fields)-1]
		if !strings.HasPrefix(arg, "-") {
			if filepath.IsAbs(arg) {
				candidates = append(candidates, arg)
			} else {
				if spec.WorkDir != "" {
					candidates = append(candidates, filepath.Join(spec.WorkDir, arg))
				}
				candidates = append(candidates, arg)
				if specDir := filepath.Dir(specPath); specDir != "" {
					candidates = append(candidates, filepath.Join(specDir, filepath.Base(arg)))
				}
			}
		}
	}
	if specDir := filepath.Dir(specPath); specDir != "" {
		candidates = append(candidates, filepath.Join(specDir, "fixtures"))
	}
	candidates = append(candidates, filepath.Join("docs", "tutorials", "fixtures"))

	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if isDir(abs) {
			return abs, nil
		}
	}
	return "", fmt.Errorf("fixture directory not found (checked %s)", strings.Join(candidates, ", "))
}

// copyFixtureWorkspace copies srcDir into dstDir and stamps deterministic
// modification times on every regular file so initial ordering is reproducible.
func copyFixtureWorkspace(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	var relFiles []string
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		relFiles = append(relFiles, rel)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(relFiles)
	baseTime := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for i, rel := range relFiles {
		ts := baseTime.Add(-time.Duration(i) * time.Hour)
		if err := os.Chtimes(filepath.Join(dstDir, rel), ts, ts); err != nil {
			return err
		}
	}
	return nil
}

// runTutorialSpec executes spec headlessly on an isolated scratch copy of its
// fixture workspace so the checked-in fixture directory is never modified.
func runTutorialSpec(specPath string) (tutorial.Result, string, error) {
	spec, err := tutorial.LoadSpec(specPath)
	if err != nil {
		return tutorial.Result{}, "", err
	}
	fixtureDir, err := resolveFixtureDir(specPath, spec)
	if err != nil {
		return tutorial.Result{}, "", err
	}
	tmp, err := os.MkdirTemp("", "o-md-tutorial-*")
	if err != nil {
		return tutorial.Result{}, "", err
	}
	defer os.RemoveAll(tmp)

	root := filepath.Join(tmp, "fixtures")
	if err := copyFixtureWorkspace(fixtureDir, root); err != nil {
		return tutorial.Result{}, "", fmt.Errorf("copy fixture workspace: %w", err)
	}
	trashDir := filepath.Join(tmp, "trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		return tutorial.Result{}, "", err
	}

	st := newStore()
	st.Data = filepath.Join(tmp, "data")
	st.Roots = []string{root}
	st.Now = func() time.Time { return time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC) }
	st.Env = func(string) (string, bool) { return "", false }
	st.Trash = func(p string) error {
		return os.Rename(p, filepath.Join(trashDir, filepath.Base(p)))
	}
	st.FromTrash = func(p string) string {
		cand := filepath.Join(trashDir, filepath.Base(p))
		if exists(cand) {
			return cand
		}
		return ""
	}

	env := newEnv(st, Config{
		Cwd:    root,
		Getenv: func(string) string { return "" },
	})
	sh := newShell(env, "")
	drv := &omdTutorialDriver{drv: newDriver(sh, spec.Width, spec.Height)}
	res, err := tutorial.Run(spec, drv, defaultBindings())
	if err != nil {
		return tutorial.Result{}, "", fmt.Errorf("%w\n--- rendered frame ---\n%s", err, drv.RenderPlain())
	}
	return res, fixtureDir, nil
}

func cmdTutorialBuild(argv []string, stdout, stderr io.Writer) error {
	a, err := parseArgs(argv, "vhs", "help", "h")
	if err != nil {
		return err
	}
	if a.has("help") || a.has("h") {
		fmt.Fprintln(stdout, "usage: o-md tutorial build [--spec PATH] [--out DIR] [--vhs]")
		return nil
	}
	specPath := a.flags["spec"]
	if specPath == "" {
		specPath = defaultTutorialSpec
	}
	outDir := a.flags["out"]
	if outDir == "" {
		outDir = defaultTutorialOut
	}
	runVHS := a.has("vhs")

	res, fixtureDir, err := runTutorialSpec(specPath)
	if err != nil {
		return err
	}

	bindings := defaultBindings()
	videoName := ""
	if runVHS {
		videoName = "o-md.mp4"
	}
	opts := tutorial.BundleOptions{
		HTML: tutorial.HTMLOptions{
			VideoPath:  videoName,
			IncludeTOC: true,
		},
		Tape: tutorial.TapeOptions{
			OutputMP4:   "o-md.mp4",
			WidthPx:     1280,
			HeightPx:    720,
			FontSize:    16,
			Padding:     16,
			TypingSpeed: "50ms",
			Theme:       res.Spec.Theme,
			LaunchMs:    1500,
		},
	}

	paths, err := tutorial.WriteBundle(outDir, res, bindings, opts)
	if err != nil {
		return err
	}

	var mp4Path string
	if runVHS {
		mp4Path, err = renderTutorialVHS(res.Spec, fixtureDir, outDir, bindings, opts.Tape, stderr)
		if err != nil {
			return err
		}
	}

	fmt.Fprintf(stdout, "tutorial build: %s\n", paths.Dir)
	fmt.Fprintf(stdout, "  html: %s\n", paths.HTML)
	fmt.Fprintf(stdout, "  tape: %s\n", paths.Tape)
	fmt.Fprintf(stdout, "  srt:  %s\n", paths.SRT)
	fmt.Fprintf(stdout, "  data: %s\n", paths.DataJSON)
	if mp4Path != "" {
		fmt.Fprintf(stdout, "  mp4:  %s\n", mp4Path)
	}
	return nil
}

func findVHS() (string, error) {
	if p, err := exec.LookPath("vhs"); err == nil {
		return p, nil
	}
	if _, err := os.Stat("/opt/homebrew/bin/vhs"); err == nil {
		return "/opt/homebrew/bin/vhs", nil
	}
	return "", errors.New("vhs binary not found on PATH or at /opt/homebrew/bin/vhs")
}

// renderTutorialVHS runs Charm VHS against an isolated scratch copy of
// fixtureDir with clean XDG_CONFIG_HOME and O_MD_DATA directories so neither
// docs/tutorials/fixtures nor the user's clipboard/config are modified.
func renderTutorialVHS(spec tutorial.Spec, fixtureDir, outDir string, bindings []core.Binding, tapeOpts tutorial.TapeOptions, stderr io.Writer) (string, error) {
	vhsBin, err := findVHS()
	if err != nil {
		return "", err
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absOut, 0o755); err != nil {
		return "", err
	}

	tmp, err := os.MkdirTemp("", "o-md-vhs-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	scratchFixtures := filepath.Join(tmp, "fixtures")
	if err := copyFixtureWorkspace(fixtureDir, scratchFixtures); err != nil {
		return "", fmt.Errorf("prepare vhs fixture copy: %w", err)
	}
	cfgDir := filepath.Join(tmp, "config", "o-md")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), []byte("{\n  \"clipboard\": false\n}\n"), 0o644); err != nil {
		return "", err
	}
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", err
	}

	mp4Path := filepath.Join(absOut, "o-md.mp4")
	vhsSpec := spec
	vhsSpec.WorkDir = ""
	vhsSpec.Command = "o-md " + scratchFixtures
	vhsTapeOpts := tapeOpts
	vhsTapeOpts.OutputMP4 = "o-md.mp4"

	tapePath := filepath.Join(tmp, "o-md.tape")
	tapeBody := tutorial.RenderTape(vhsSpec, bindings, vhsTapeOpts)
	if err := os.WriteFile(tapePath, []byte(tapeBody), 0o644); err != nil {
		return "", err
	}

	cmd := exec.Command(vhsBin, tapePath)
	cmd.Dir = absOut
	cmd.Env = append(os.Environ(),
		"XDG_CONFIG_HOME="+filepath.Join(tmp, "config"),
		"O_MD_DATA="+dataDir,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if len(out) > 0 {
			fmt.Fprintln(stderr, string(out))
		}
		return "", fmt.Errorf("vhs %s: %w", tapePath, err)
	}
	info, err := os.Stat(mp4Path)
	if err != nil || info.Size() == 0 {
		return "", fmt.Errorf("vhs did not produce non-empty %s", mp4Path)
	}
	return mp4Path, nil
}
