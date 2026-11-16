package main

import (
	"testing"
	"time"

	"ofam.dev/ochazuke"
	"ofam.dev/ochazuke/rulecheck"
)

// TestRules runs ochazuke's hiddenkeys over o-md's runtimes and the recorded
// places in testdata/rules/places.json: a hidden default row takes no key
// that did something at any place and mode without it. The other rule
// checks have their own tests here (names, refusals, lexicon).
func TestRules(t *testing.T) {
	data := t.TempDir()
	t.Setenv("HOME", data)
	t.Setenv("XDG_CONFIG_HOME", data+"/config")
	t.Setenv("XDG_DATA_HOME", data+"/data")
	cat, err := newCatalogApp()
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(newScratchPath(data, time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)), data, true)
	if err != nil {
		t.Fatal(err)
	}
	places, err := rulecheck.LoadPlaces("testdata/rules/places.json")
	if err != nil {
		t.Fatal(err)
	}
	const own = "has its own test in this package"
	rulecheck.Check(t, rulecheck.Config{
		Runtime:  a.r,
		Runtimes: []*ochazuke.Runtime{cat.r},
		Places:   places,
		Root:     ".",
		Off: map[string]string{
			"deadkeys": own, "names": own, "refusals": own, "lexicon": own, "nouns": own,
		},
	})
}
