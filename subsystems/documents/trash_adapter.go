package documents

import (
	"ofam.dev/o-md/ext/trash"
	"runtime"
)

func TrashRun(name string, args ...string) error { return trash.Run(name, args...) }
func TrashFile(path string, run func(string, ...string) error) error {
	return trash.File(runtime.GOOS, path, run)
}
func TrashFor(platform, path string, run func(string, ...string) error) error {
	return trash.File(platform, path, run)
}
func TrashDirs(platform, home string, getenv func(string) string) []string {
	return trash.Dirs(platform, home, getenv)
}
func FindTrash(path string) string { return trash.Find(path) }
