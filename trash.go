package main

import "ofam.dev/o-md/subsystems/documents"

var trashRun = documents.TrashRun

func systemTrash(path string) error { return documents.TrashFile(path, trashRun) }
func trashFile(platform, path string, run func(string, ...string) error) error {
	return documents.TrashFor(platform, path, run)
}
func trashDirs(platform, home string, getenv func(string) string) []string {
	return documents.TrashDirs(platform, home, getenv)
}
func inSystemTrash(path string) string { return documents.FindTrash(path) }
