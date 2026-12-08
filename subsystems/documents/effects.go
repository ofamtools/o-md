package documents

import (
	"errors"
	"io/fs"
	"ofam.dev/o-md/subsystems/values"
)

type Effects struct {
	files    *Files
	effects  []values.Effect
	inverses []func() error
}

func NewEffects(effects []values.Effect) *Effects {
	return &Effects{files: NewFiles(), effects: effects}
}
func (e *Effects) Apply() error {
	for _, effect := range e.effects {
		undo, err := e.perform(effect)
		if err != nil {
			return errors.Join(err, e.Rollback())
		}
		e.inverses = append(e.inverses, undo)
	}
	return nil
}
func (e *Effects) Rollback() error {
	var errs []error
	for i := len(e.inverses) - 1; i >= 0; i-- {
		errs = append(errs, e.inverses[i]())
	}
	e.inverses = nil
	return errors.Join(errs...)
}
func (e *Effects) perform(effect values.Effect) (func() error, error) {
	switch effect.Operation {
	case "move":
		return e.move(effect)
	case "write":
		return e.write(effect)
	case "timestamp":
		return e.timestamp(effect)
	default:
		return nil, errors.New("unknown filesystem effect: " + effect.Operation)
	}
}
func (e *Effects) move(effect values.Effect) (func() error, error) {
	if effect.From == effect.To {
		return func() error { return nil }, nil
	}
	if err := e.files.Move(effect.From, effect.To); err != nil {
		if Published(err) {
			return nil, errors.Join(err, e.files.Move(effect.To, effect.From))
		}
		return nil, err
	}
	return func() error { return e.files.Move(effect.To, effect.From) }, nil
}
func (e *Effects) write(effect values.Effect) (func() error, error) {
	prior, err := e.files.Read(effect.To)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return nil, err
	}
	if err = e.files.Write(effect.To, effect.Content); err != nil {
		if Published(err) {
			return nil, errors.Join(err, e.restore(effect.To, prior, missing))
		}
		return nil, err
	}
	return func() error {
		if missing {
			return e.files.Remove(effect.To)
		}
		return e.files.Write(effect.To, prior)
	}, nil
}
func (e *Effects) timestamp(effect values.Effect) (func() error, error) {
	info, err := e.files.Stat(effect.To)
	if err != nil {
		return nil, err
	}
	prior := info.ModTime()
	if err = e.files.Touch(effect.To, effect.Modified); err != nil {
		return nil, err
	}
	return func() error { return e.files.Touch(effect.To, prior) }, nil
}

func (e *Effects) restore(path string, prior []byte, missing bool) error {
	if missing {
		return e.files.Remove(path)
	}
	return e.files.Write(path, prior)
}
