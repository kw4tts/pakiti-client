// Package osdetect resolves the "system" header field.
//
// It replaces the probe chain in find_system (src/perl/pakiti-client:182-231). The probe
// order is part of the output contract: the first probe that matches wins. Each probe takes
// a file reader and an uname runner so tests can feed fixture contents instead of touching
// /etc.
package osdetect

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/CESNET/pakiti-client/internal/execx"
)

// Files is the set of host files a probe may need to read. ok is false when the path does
// not exist (or cannot be read), which is what the legacy -f test approximated.
type Files func(path string) (data []byte, ok bool)

// Uname runs the uname command with the given single flag and returns its raw output.
type Uname func(flag string) (string, error)

// LSBRelease runs lsb_release with the given flag (-i or -r) and returns its raw output.
type LSBRelease func(flag string) (string, error)

// Probes bundles the host accessors. Nil Uname or LSBRelease means the command is not
// available, which makes the corresponding probe fail the same way the legacy client did
// when it had no path for the command.
type Probes struct {
	Files      Files
	Uname      Uname
	LSBRelease LSBRelease
}

// releaseFiles are checked first, in this order. A host with both (a Fedora host with a
// compatibility /etc/redhat-release) is described by the redhat-release text, because the
// legacy loop returned on the first existing file.
var releaseFiles = []string{"/etc/redhat-release", "/etc/fedora-release"}

// Detect returns the operating system description, or "" when no probe matches.
//
// The probes, in order:
//
//  1. /etc/redhat-release, then /etc/fedora-release -> whole file, stripped (an empty
//     file falls through to the next probe, like a failed read_file1)
//  2. /etc/os-release  -> "NAME VERSION_ID", every '"' deleted first
//  3. /etc/SuSE-release -> first line containing "suse" (case-insensitive), stripped
//  4. /etc/freebsd-update.conf -> `uname -rs`
//  5. /etc/mygate -> `uname -rsv`
//  6. lsb_release -i / -r -> "<Distributor> <Release>", only when both match
//
// "" means "unknown operating system": the caller turns that into the legacy fatal error,
// because Perl's find_system died at that point.
func (p Probes) Detect() (string, error) {
	for _, path := range releaseFiles {
		if data, ok := p.Files(path); ok {
			if s := execx.Strip(string(data)); s != "" {
				return s, nil
			}
		}
	}

	if data, ok := p.Files("/etc/os-release"); ok {
		name, version := parseOSRelease(string(data))
		return strings.TrimSpace(name + " " + version), nil
	}

	if data, ok := p.Files("/etc/SuSE-release"); ok {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.Contains(strings.ToLower(line), "suse") {
				return execx.Strip(line), nil
			}
		}
		return "", fmt.Errorf("pakiti-client: no SUSE line in /etc/SuSE-release")
	}

	if _, ok := p.Files("/etc/freebsd-update.conf"); ok {
		return p.uname1("-rs")
	}

	if _, ok := p.Files("/etc/mygate"); ok {
		return p.uname1("-rsv")
	}

	if p.LSBRelease != nil {
		if s, ok := p.lsb(); ok {
			return s, nil
		}
	}
	return "", nil
}

// uname1 is output1($uname, $flag): run, strip, fail when empty.
func (p Probes) uname1(flag string) (string, error) {
	if p.Uname == nil {
		return "", fmt.Errorf("pakiti-client: no uname command available")
	}
	out, err := p.Uname(flag)
	if err != nil {
		return "", fmt.Errorf("pakiti-client: uname %s failed: %w", flag, err)
	}
	s := execx.Strip(out)
	if s == "" {
		return "", fmt.Errorf("pakiti-client: uname returned nothing")
	}
	return s, nil
}

// The legacy regexps anchored on the literal lsb_release labels. Both must match for the
// probe to count, which is why the result is returned with an ok flag.
var (
	distributorRe = regexp.MustCompile(`^Distributor\s+ID\s*:\s+(\S+?)\s*$`)
	releaseRe     = regexp.MustCompile(`^Release\s*:\s+(\S+?)\s*$`)
)

func (p Probes) lsb() (string, bool) {
	id, err := p.LSBRelease("-i")
	if err != nil {
		return "", false
	}
	dist := distributorRe.FindStringSubmatch(id)
	rel, err := p.LSBRelease("-r")
	if err != nil {
		return "", false
	}
	version := releaseRe.FindStringSubmatch(rel)
	if dist == nil || version == nil {
		return "", false
	}
	return execx.Strip(dist[1]) + " " + execx.Strip(version[1]), true
}

// parseOSRelease extracts NAME and VERSION_ID from os-release content. It reproduces the
// Perl behaviour exactly, including its quirks: every '"' is deleted, and each line is fed
// to map{split /=/, $_} then assigned to a hash, so only a line that splits into exactly
// two fields contributes (a third '=' on the line means the pair is silently dropped, and
// so is "NAME = x" with spaces around the '='). The last occurrence of a key wins.
func parseOSRelease(text string) (name, version string) {
	text = strings.ReplaceAll(text, `"`, "")
	for _, line := range strings.Split(text, "\n") {
		parts := strings.Split(line, "=")
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "NAME":
			name = parts[1]
		case "VERSION_ID":
			version = parts[1]
		}
	}
	return name, version
}
