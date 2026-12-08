package files

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReportsPublicationAfterSyncFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.json")
	failure := errors.New("injected directory sync")
	err := write(path, []byte("committed"), func(string) error { return failure })
	var state interface{ Published() bool }
	if !errors.Is(err, failure) || !errors.As(err, &state) || !state.Published() {
		t.Fatalf("lost publication state: %v", err)
	}
	b, readErr := os.ReadFile(path)
	if readErr != nil || string(b) != "committed" {
		t.Fatalf("expected published bytes: %s %v", b, readErr)
	}
}
