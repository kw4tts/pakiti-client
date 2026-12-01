package opts

import (
	"os"
	"strings"
)

// searchPath is the hard-coded PATH used by which() in the Perl implementation
// (src/perl/pakiti-client:41-48). It deliberately does not consult $PATH: the report
// is produced by root from cron, where $PATH is attacker-influenced and short.
var searchPath = []string{"/bin", "/usr/bin", "/sbin", "/usr/sbin"}

// LookPath resolves name against searchPath and returns the full path, or "" when the
// command is absent. Any explicit "is this command usable" decision is left to the
// caller, matching the Perl behaviour where an empty override means "not available".
func LookPath(name string) string {
	for _, dir := range searchPath {
		if executable(dir + "/" + name) {
			return dir + "/" + name
		}
	}
	return ""
}

// LookPathIn is LookPath against an explicit set of directories; tests use it to point
// at fixture binaries in testdata/bin.
func LookPathIn(dirs []string, name string) string {
	for _, dir := range dirs {
		if executable(dir + "/" + name) {
			return dir + "/" + name
		}
	}
	return ""
}

func executable(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	return fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// runnable reports whether a command path looks usable, i.e. contains a slash.
// Bare names are rejected: the Perl code only ever sets paths from which() or from the
// user, and letting a bare name through would reintroduce $PATH lookups.
func runnable(path string) bool {
	return strings.ContainsRune(path, '/')
}
