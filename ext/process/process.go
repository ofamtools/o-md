// Package process is the OS process boundary.
package process

import (
	"fmt"
	"os/exec"
	"strings"
)

func Start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("web viewer: %w", err)
	}
	return cmd.Process.Release()
}
func LookPath(name string) (string, error) { return exec.LookPath(name) }
func Input(name, text string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
