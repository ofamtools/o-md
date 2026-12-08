package documents

import (
	"io/fs"
	"ofam.dev/o-md/ext/files"
	"time"
)

// Files is the persistence port shared through interfaces with other peers.
type Files struct{ write func(string, []byte) error }

func NewFiles() *Files                            { return &Files{} }
func (f *Files) Read(path string) ([]byte, error) { return files.Read(path) }
func (f *Files) Write(path string, data []byte) error {
	if f.write != nil {
		return f.write(path, data)
	}
	return files.Write(path, data)
}
func (f *Files) WithLock(path string, fn func() error) error { return files.WithLock(path, fn) }
func (f *Files) Stat(path string) (fs.FileInfo, error)       { return files.Stat(path) }
func (f *Files) Lstat(path string) (fs.FileInfo, error)      { return files.Lstat(path) }
func (f *Files) ReadDir(path string) ([]fs.DirEntry, error)  { return files.ReadDir(path) }
func (f *Files) Mkdir(path string, mode fs.FileMode) error   { return files.Mkdir(path, mode) }
func (f *Files) Remove(path string) error                    { return files.Remove(path) }
func (f *Files) Rename(from, to string) error                { return files.Rename(from, to) }
func (f *Files) Move(from, to string) error                  { return files.Move(from, to) }
func (f *Files) New(path string, data []byte) error          { return files.New(path, data) }
func (f *Files) Walk(path string, fn fs.WalkDirFunc) error   { return files.Walk(path, fn) }
func (f *Files) Glob(pattern string) ([]string, error)       { return files.Glob(pattern) }

func (f *Files) Touch(path string, modified time.Time) error { return files.Touch(path, modified) }
