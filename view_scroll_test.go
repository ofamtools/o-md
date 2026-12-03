package main

import (
	"fmt"
	"strings"
	"testing"

	"ofam.dev/ochazuke/tutorial"
	"ofam.dev/ochazuke/ui"
)

// The ? window, the document list and the reader all move on their keys
// and draw differently afterwards (the library caches built views, so a
// window that is not driven through its model would stay put).
func TestViewsScrollAndSelect(t *testing.T) {
	st, root := testStore(t)
	for i := 0; i < 8; i++ {
		body := "# Doc " + fmt.Sprint(i) + "\n\n" + strings.Repeat("line of text\n\n", 80)
		if _, err := st.Create(fmt.Sprintf("doc%d", i), root, &body); err != nil {
			t.Fatal(err)
		}
	}
	env := newEnv(st, Config{Cwd: root, Getenv: func(string) string { return "" }})
	sh := newShell(env, "")
	d := newDriver(sh, 120, 32)
	screen := func() string {
		f, _ := ui.Render(env.view(sh.State), env.Theme, nodeReader, 120, 32)
		return tutorial.StripANSI(f.ANSI)
	}
	app := func() App { return appOf(sh.State) }

	// List: j moves the selection and the drawn frame.
	before, idx := screen(), app().List.SelectedIdx
	d.keys("j", "j", "j")
	if app().List.SelectedIdx != idx+3 || screen() == before {
		t.Fatalf("j did not move the list: %d -> %d", idx, app().List.SelectedIdx)
	}

	// Reader: j scrolls after tab.
	d.keys("tab")
	before, off := screen(), app().Reader.Offset
	d.keys("j", "j", "j")
	if app().Reader.Offset <= off || screen() == before {
		t.Fatalf("j did not scroll the reader: %d -> %d", off, app().Reader.Offset)
	}
	d.keys("G")
	if app().Reader.Offset <= off+3 {
		t.Fatalf("G did not scroll the reader to the end: %d", app().Reader.Offset)
	}
	d.keys("tab")

	// Help: j and G scroll the ? window.
	d.keys("?")
	off2 := func() int { n, _ := modalData(sh.State, modalHelp).(int); return n }
	first := screen()
	if off2() != 0 || len(sh.State.Modals) != 1 {
		t.Fatalf("? did not open help at the top")
	}
	d.keys("j", "j", "j")
	if off2() != 3 || screen() == first {
		t.Fatalf("j did not scroll help: offset %d", off2())
	}
	d.keys("G")
	if off2() < 4 {
		t.Fatalf("G did not scroll help to the end: offset %d", off2())
	}
}
