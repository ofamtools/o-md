// Package files is the filesystem and advisory-lock adapter.
package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func Read(path string) ([]byte, error)           { return os.ReadFile(path) }
func Stat(path string) (fs.FileInfo, error)      { return os.Stat(path) }
func Lstat(path string) (fs.FileInfo, error)     { return os.Lstat(path) }
func ReadDir(path string) ([]fs.DirEntry, error) { return os.ReadDir(path) }
func Mkdir(path string, mode fs.FileMode) error  { return os.MkdirAll(path, mode) }
func Remove(path string) error                   { return os.Remove(path) }
func Rename(from, to string) error               { return os.Rename(from, to) }
func Walk(path string, fn fs.WalkDirFunc) error  { return filepath.WalkDir(path, fn) }
func Glob(pattern string) ([]string, error)      { return filepath.Glob(pattern) }
func WithLock(path string, fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}
func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func Write(path string, data []byte) error { return write(path, data, syncDir) }
func write(path string, data []byte, syncDirectory func(string) error) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		path = resolved
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	mode := fs.FileMode(0600)
	if s, err := os.Stat(path); err == nil {
		mode = s.Mode().Perm()
	}
	f, err := os.CreateTemp(dir, ".o-md-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	_, werr := f.Write(data)
	err = errors.Join(werr, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return publication(syncDirectory(dir))
}
func New(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	err = errors.Join(werr, f.Sync(), f.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	if err := syncDir(filepath.Dir(path)); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
func Move(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return &os.PathError{Op: "move regular file", Path: from, Err: fs.ErrInvalid}
	}
	if err = os.Link(from, to); err != nil {
		return err
	}
	if err = os.Remove(from); err != nil {
		return errors.Join(err, os.Remove(to))
	}
	return publication(errors.Join(syncDir(filepath.Dir(from)), syncDir(filepath.Dir(to))))
}

func Touch(path string, modified time.Time) error { return os.Chtimes(path, modified, modified) }

type publicationError struct{ cause error }

func (e *publicationError) Error() string {
	return "file published; directory sync failed: " + e.cause.Error()
}
func (e *publicationError) Unwrap() error   { return e.cause }
func (e *publicationError) Published() bool { return true }
func publication(err error) error {
	if err == nil {
		return nil
	}
	return &publicationError{cause: err}
}
