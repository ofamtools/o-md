package delivery

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

type Ledger struct {
	files Persistence
	path  string
}

func NewLedger(files Persistence, path string) *Ledger { return &Ledger{files: files, path: path} }
func (l *Ledger) entries() (map[string]json.RawMessage, error) {
	data, err := l.files.Read(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, err
	}
	entries := map[string]json.RawMessage{}
	if err = json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("delivery receipt ledger: %w", err)
	}
	return entries, nil
}
func (l *Ledger) Contains(receipt Receipt) (bool, error) {
	entries, err := l.entries()
	if err != nil {
		return false, err
	}
	_, ok := entries[receipt.Key()]
	return ok, nil
}
func (l *Ledger) Record(receipt Receipt) error {
	entries, err := l.entries()
	if err != nil {
		return err
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	entries[receipt.Key()] = data
	data, err = json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return l.files.Write(l.path, append(data, '\n'))
}
