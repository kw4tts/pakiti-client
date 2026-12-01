// Package rpm reproduces the Red Hat package list of find_packages
// (src/perl/pakiti-client:261-278).
//
// The legacy code ran
//
//	qx($rpm -qa --queryformat "%{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}\n")
//
// through /bin/sh and then post-processed each line: an "(none)" epoch became "0", lines
// for the gpg-pubkey pseudo-package were dropped, and the rest was sorted. When rpm exits
// non-zero the legacy code returned without setting packages, which is what makes
// selection fall through to dpkg-query on a broken rpm database; ErrNotWorking carries
// that meaning here.
package rpm

import (
	"regexp"
	"sort"
	"strings"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

func init() { pkg.Register("rpm", NewRPM) }

// NewRPM returns a packager backed by the given rpm binary.
func NewRPM(r pkg.Runner, path string) pkg.Packager { return &rpm{runner: r, path: path} }

// queryFormat is passed as a single argv entry, so the shell no longer sees it. The
// trailing "\n" is part of the value: rpm does not append a newline after the last
// package, and the report needs one line per package.
const queryFormat = "%{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}\n"

// noneEpoch matches the tab-prefixed "(none):" epoch marker. The legacy substitution was
// global (s{\t\(none\):}{\t0:}g), so every occurrence on a line is replaced.
var noneEpoch = regexp.MustCompile(`\t\(none\):`)

type rpm struct {
	runner pkg.Runner
	path   string
}

// Name implements pkg.Packager.
func (*rpm) Name() string { return "rpm" }

// Packages implements pkg.Packager.
func (p *rpm) Packages() (string, error) {
	stdout, stderr, err := p.runner.RunWithStderr(p.path, "-qa", "--queryformat", queryFormat)
	if err != nil {
		// The legacy code did "return if $?" here: no packages, no error, so the next
		// candidate gets a chance. stderr is deliberately not surfaced; the value is
		// only kept for callers that want to log it later.
		_ = stderr
		return "", pkg.ErrNotWorking
	}
	return parse(string(stdout)), nil
}

// parse turns rpm -qa output into the package block body: each package on its own line,
// sorted, the body being join("", sort(@list)). Because the query format ends each line
// with "\n", the concatenation is just the sorted lines.
func parse(output string) string {
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "gpg-pubkey\t") {
			continue
		}
		out = append(out, noneEpoch.ReplaceAllString(line, "\t0:"))
	}
	sort.Strings(out)
	var b strings.Builder
	for _, line := range out {
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}
