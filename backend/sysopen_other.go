//go:build !windows

package main

import "path/filepath"

func openFileDefault(path string) error { return xdgOpen(path) }

func openDirInExplorer(dir string) error { return xdgOpen(dir) }

func revealInExplorer(path string) error { return xdgOpen(filepath.Dir(path)) }
