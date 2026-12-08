// Package host adapts the Matomeru command transport.
package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Runner is replaceable so callers can exercise the real CLI protocol without a daemon.
type Runner interface {
	Output(context.Context, string, ...string) ([]byte, error)
}
type commandRunner struct{}

func (commandRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 500 * time.Millisecond
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

type Host struct {
	runner  Runner
	command string
}

func New(command string, runner Runner) *Host {
	if command == "" {
		command = os.Getenv("O_MD_MTM")
	}
	if command == "" {
		command = "mtm"
	}
	if runner == nil {
		runner = commandRunner{}
	}
	return &Host{runner: runner, command: command}
}
func (h *Host) Send(pane, prompt string) error {
	_, err := h.runner.Output(context.Background(), h.command, "msg", "send", pane, "--kind", "request", prompt)
	return err
}
func (h *Host) Agents() ([]map[string]any, error) {
	out, err := h.runner.Output(context.Background(), h.command, "agent", "scan", "--all_sessions", "--json")
	if err != nil {
		return nil, err
	}
	var doc map[string]json.RawMessage
	if err = json.Unmarshal(out, &doc); err != nil {
		return nil, err
	}
	var rows []map[string]any
	err = json.Unmarshal(doc["agents"], &rows)
	return rows, err
}
func (h *Host) WebURL(path string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	out, err := h.runner.Output(ctx, h.command, "web", "url", path)
	if err != nil {
		return "", false
	}
	url := strings.TrimSpace(string(out))
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", false
	}
	return url, true
}
