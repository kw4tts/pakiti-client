package main

import (
	"os"

	"github.com/CESNET/pakiti-client/internal/execx"
)

// hostSystem adapts the real host to collect.System and pkg.Runner.
//
// Command paths are absolute and come from opts.LookPath or from --<command>; there is no
// shell anywhere in the path, which is the main behavioural difference from the Perl code.
type hostSystem struct{}

// Run implements collect.System: either the output or an error.
func (hostSystem) Run(path string, args ...string) ([]byte, error) {
	return execx.Check(execx.Command{Path: path, Args: args})
}

// RunWithStderr implements pkg.Runner: the package back-ends need stderr to explain why a
// database lookup failed, and need the stdout even when the command failed.
func (hostSystem) RunWithStderr(path string, args ...string) (stdout, stderr []byte, err error) {
	res, err := execx.Run(execx.Command{Path: path, Args: args})
	return res.Stdout, res.Stderr, err
}

// ReadFile implements collect.System.
func (hostSystem) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
