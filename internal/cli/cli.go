// Package cli holds the user-facing text: the manual page source and the short usage
// text printed by --help.
//
// Go replaces Pod::Usage with a plain-text manual kept here (manual.txt). The rendered
// man page (docs/pakiti-client.1) is generated from it by cmd/gen-man, which replaces
// Makefile's pod2man step. Keep manual.txt in sync with the POD in
// src/perl/pakiti-client:590+ until the Go version is the default; after that, it is the
// source of truth.
package cli

import (
	_ "embed"
	"strings"
)

//go:embed manual.txt
var manual string

// usage is what Pod::Usage prints for --help, i.e. the SYNOPSIS section.
const usage = `Usage:
    pakiti-client [options]

    pakiti-client - report the list of installed packages to a collecting server

Try --manual for the full manual.
`

// HelpText returns the short usage text.
func HelpText() string { return usage }

// ManualText returns the full manual.
func ManualText() string { return manual }

// ManPageName is the installed file name of the generated man page.
const ManPageName = "pakiti-client.1"

// ManPageTitle is the man page header, matching pod2man's -c/-r flags in the old
// Makefile so the installed manual looks unchanged.
const (
	ManPageSection = "1"
	ManPageCenter  = "System Manager's Manual"
	ManPageRelease = "pakiti v3"
)

// SectionTitles lists the manual sections in order; cmd/gen-man turns these into roff
// .SH directives.
func SectionTitles() []string {
	var out []string
	for _, line := range strings.Split(manual, "\n") {
		if rest, ok := strings.CutPrefix(line, "== "); ok {
			out = append(out, strings.TrimSuffix(rest, " =="))
		}
	}
	return out
}
