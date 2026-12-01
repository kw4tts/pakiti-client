// Package osdetect resolves the "system" header field.
//
// It replaces the probe chain in find_system (src/perl/pakiti-client:182-231). The probe
// order is part of the output contract: the first file that exists wins. Each probe takes
// a file reader so tests can feed fixture contents instead of touching /etc.
package osdetect

import (
	"strings"

	"github.com/CESNET/pakiti-client/internal/execx"
)

// Files is the set of host files a probe may need to read. A nil function means the file
// does not exist.
type Files func(path string) ([]byte, bool)

// Uname runs the uname command with the given flags and returns its output.
type Uname func(flag string) (string, error)

// Detect returns the operating system description, or "" when no probe matches.
//
// Status: SCAFFOLD. The full list, in order:
//
//  1. /etc/redhat-release   -> whole file, stripped
//  2. /etc/fedora-release   -> whole file, stripped
//  3. /etc/os-release       -> "NAME VERSION_ID" with quotes removed
//  4. /etc/SuSE-release     -> first line containing "suse", stripped
//  5. /etc/freebsd-update.conf -> uname -rs
//  6. /etc/mygate           -> uname -rsv
//  7. lsb_release -i / -r   -> "DistributorID Release"
//
// (Devuan, added in 3.0.2, is covered by /etc/os-release; keep the order byte-exact.)
func Detect(files Files, uname Uname) (string, error) {
	_ = uname
	if data, ok := files("/etc/redhat-release"); ok {
		if s := execx.Strip(string(data)); s != "" {
			return s, nil
		}
	}
	if data, ok := files("/etc/fedora-release"); ok {
		if s := execx.Strip(string(data)); s != "" {
			return s, nil
		}
	}
	// TODO(migration): /etc/os-release, SuSE, FreeBSD, mygate, lsb_release.
	return "", nil
}

// parseOSRelease extracts NAME and VERSION_ID from os-release content. Kept here rather
// than inlined because /etc/os-release has many quoting styles and we must match the Perl
// behaviour (which just deletes every '"' and splits on '=').
func parseOSRelease(data []byte) (name, version string) {
	text := strings.ReplaceAll(string(data), `"`, "")
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "NAME":
			name = v
		case "VERSION_ID":
			version = v
		}
	}
	return name, version
}
