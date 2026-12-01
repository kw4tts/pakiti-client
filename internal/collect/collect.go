// Package collect gathers the machine facts that go into a report: host name, kernel,
// architecture, CPU model, operating system and installed packages.
//
// Status: SCAFFOLD. Each fact maps to one function in the Perl source; the mapping and the
// exact shell-outs to port are in AGENTS_migration.md.
package collect

import "github.com/CESNET/pakiti-client/internal/execx"

// System provides the external commands collection needs. Tests inject a fake.
type System interface {
	// Run executes a command and returns its stdout; an error means the command could
	// not be run.
	Run(path string, args ...string) ([]byte, error)
	// ReadFile reads a file from the host.
	ReadFile(path string) ([]byte, error)
}

// Options is the subset of user configuration that affects collection.
type Options struct {
	// Host overrides the detected host name.
	Host string
	// Site and Tag are copied into the header verbatim (already trimmed).
	Site string
	Tag  string
	// SvmonReport selects the svmon report instead of packages.
	SvmonReport bool
	// Commands holds resolved paths, keyed by command name ("rpm", "uname", ...). An
	// empty value means "not available on this host", which is meaningful: the packager
	// is chosen by which command exists.
	Commands map[string]string
}

// Strip re-exports execx.Strip for callers inside this package.
func Strip(s string) string { return execx.Strip(s) }
