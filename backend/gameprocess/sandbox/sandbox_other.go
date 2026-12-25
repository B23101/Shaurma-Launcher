//go:build !windows && !linux

package sandbox

import "os"

func Available() error                   { return ErrUnavailable }
func Setup(Spec) ([]string, bool, error) { return nil, false, ErrUnavailable }
func SetupElevated([]string) error       { return ErrUnavailable }
func Start(Spec) (*os.Process, error)    { return nil, ErrUnavailable }
func Release([]string) error             { return nil }
