package host

import (
	"context"
	"reflect"
	"testing"
)

type runnerProbe struct{ argv []string }

func (r *runnerProbe) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	r.argv = append([]string{name}, args...)
	return nil, nil
}
func TestMailboxCommand(t *testing.T) {
	runner := &runnerProbe{}
	if err := New("fake-mtm", runner).Send("pane-id", "one\ntwo"); err != nil {
		t.Fatal(err)
	}
	want := []string{"fake-mtm", "msg", "send", "pane-id", "--kind", "request", "one\ntwo"}
	if !reflect.DeepEqual(runner.argv, want) {
		t.Fatalf("argv=%q want %q", runner.argv, want)
	}
}
