package delivery

import (
	"fmt"
	"ofam.dev/o-md/ext/host"
	"ofam.dev/o-md/ext/process"
)

type systemTransport struct{ host *host.Host }

func NewTransport() Transport { return &systemTransport{host: host.New("", nil)} }
func (t *systemTransport) Send(pane, prompt string, now bool) error {
	target, err := t.target(pane, now)
	if err != nil {
		return err
	}
	return t.host.Send(target, prompt)
}
func (t *systemTransport) target(pane string, now bool) (string, error) {
	rows, err := t.host.Agents()
	if err != nil && now {
		return "", err
	}
	for _, row := range rows {
		id, _ := row["window_id"].(string)
		name, _ := row["name"].(string)
		if id != pane && name != pane {
			continue
		}
		ready, _ := row["ready"].(bool)
		if now && !ready {
			return "", fmt.Errorf("pane %s is not at rest (%v); not sent (without --now it is queued)", pane, row["state"])
		}
		return id, nil
	}
	return pane, nil
}
func Agents() ([]map[string]any, error)                    { return host.New("", nil).Agents() }
func WebURL(path string) (string, bool)                    { return host.New("", nil).WebURL(path) }
func Start(name string, args ...string) error              { return process.Start(name, args...) }
func FindProgram(name string) (string, error)              { return process.LookPath(name) }
func ProcessInput(name, text string, args ...string) error { return process.Input(name, text, args...) }
