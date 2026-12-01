// Package bsdpkg reproduces the OpenBSD/FreeBSD package list of find_packages
// (src/perl/pakiti-client:300-317).
//
// The legacy code ran `$pkg info`, then for each line
//
//	$line =~ s{\s+.*$}{};       # keep the prefix up to the first whitespace run
//	$line =~ s{-([0-9])}{\t$1}; # first "-<digit>" becomes tab + digit
//	push(@list, "$line\t$data->{arch}\n");
//
// and sorted. Two consequences of list-context qx() and the order of the substitutions
// shape the bytes, and testdata/golden/packages-pkg.txt records them:
//
//   - `s{\s+.*$}{}` does not cross the newline (no /s), so $line keeps its trailing "\n";
//   - the arch column is appended *after* that newline, so each package occupies two
//     physical lines: "bash\t5.2.15\n\tamd64\n".
//
// The architecture is the machine architecture find_system captured from `uname -m`, not
// the package's own, so every package on the host gets the same value.
package bsdpkg

import (
	"regexp"
	"sort"
	"strings"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

func init() { pkg.Register("pkg", NewBSDPkg) }

// NewBSDPkg returns a packager backed by the given pkg binary.
func NewBSDPkg(r pkg.Runner, path string) pkg.Packager { return &bsdpkg{runner: r, path: path} }

// versionSep matches a hyphen followed by a digit, which is where the package name ends
// and the version begins. Leftmost-first matching is what s{-([0-9])}{...} did, so a name
// such as "p5-Digest-SHA-5.85" becomes "p5-Digest-SHA\t5.85".
var versionSep = regexp.MustCompile(`-([0-9])`)

type bsdpkg struct {
	runner pkg.Runner
	path   string
	arch   string
}

// Name implements pkg.Packager.
func (*bsdpkg) Name() string { return "pkg" }

// SetArch implements pkg.Arch; it is called by pkg.Select before Packages.
func (p *bsdpkg) SetArch(arch string) { p.arch = arch }

// Packages implements pkg.Packager.
func (p *bsdpkg) Packages() (string, error) {
	stdout, _, err := p.runner.RunWithStderr(p.path, "info")
	if err != nil {
		return "", pkg.ErrNotWorking
	}
	return parse(string(stdout), p.arch), nil
}

// parse turns pkg info output into the package block body. The description after the
// first whitespace run is dropped, the first name/version hyphen becomes a tab, the
// architecture is appended (after the retained newline), and the entries are sorted and
// concatenated.
func parse(output, arch string) string {
	if arch == "" {
		arch = "unknown"
	}
	lines := strings.SplitAfter(output, "\n")
	entries := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}
		// s{\s+.*$}{}: drop from the first whitespace run up to (not including) the
		// newline, keeping the newline.
		body := strings.TrimSuffix(line, "\n")
		if i := strings.IndexAny(body, " \t"); i >= 0 {
			body = body[:i]
		}
		if body == "" {
			continue
		}
		body = versionSep.ReplaceAllString(body, "\t$1")
		entries = append(entries, body+"\n\t"+arch+"\n")
	}
	sort.Strings(entries)
	return strings.Join(entries, "")
}
