package main

import (
	"os"

	"github.com/CESNET/pakiti-client/internal/execx"
)

// hostSystem adapts the real host to collect.System.
//
// Command paths are absolute and come from opts.LookPath or from --<command>; there is no
// shell anywhere in the path, which is the main behavioural difference from the Perl code.
type hostSystem struct{}

func (hostSystem) Run(path string, args ...string) ([]byte, error) {
	return execx.Check(execx.Command{Path: path, Args: args})
}

func (hostSystem) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
