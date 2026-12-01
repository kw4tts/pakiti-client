// Package deb reproduces the Debian package list of find_packages
// (src/perl/pakiti-client:279-299).
//
// The legacy code ran
//
//	qx($dpkg-query -W --showformat='${Status}=${Package}\t${Version}\t${Architecture}\n')
//
// through /bin/sh (the format was shell-escaped in Perl), kept only the lines whose status
// is exactly "install ok installed", removed everything up to and including the first "="
// (the Status= prefix) and sorted the rest. A non-zero exit meant "no packages, try the
// next candidate", i.e. ErrNotWorking.
package deb

import (
	"sort"
	"strings"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

func init() { pkg.Register("dpkg-query", NewDeb) }

// NewDeb returns a packager backed by the given dpkg-query binary.
func NewDeb(r pkg.Runner, path string) pkg.Packager { return &deb{runner: r, path: path} }

// showFormat is passed as one argv entry; the legacy code built it with sprintf and shell
// escaping (\\\${...}), which is no longer needed.
const showFormat = "${Status}=${Package}\t${Version}\t${Architecture}\n"

// installed is the only Status value that makes it into a report.
const installed = "install ok installed"

type deb struct {
	runner pkg.Runner
	path   string
}

// Name implements pkg.Packager.
func (*deb) Name() string { return "dpkg" }

// Packages implements pkg.Packager.
func (p *deb) Packages() (string, error) {
	stdout, _, err := p.runner.RunWithStderr(p.path, "-W", "--showformat="+showFormat)
	if err != nil {
		return "", pkg.ErrNotWorking
	}
	return parse(string(stdout)), nil
}

// parse turns dpkg-query output into the package block body. A line whose Status is not
// exactly "install ok installed" is dropped; the Status= field is removed; the survivors
// are sorted and concatenated with their line endings.
func parse(output string) string {
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if !strings.HasPrefix(line, installed) {
			continue
		}
		// The legacy s{^.+?=}{} removed the shortest prefix ending in "=", i.e. the
		// Status= field, leaving any later '=' intact.
		_, rest, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out = append(out, rest)
	}
	sort.Strings(out)
	var b strings.Builder
	for _, line := range out {
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}
