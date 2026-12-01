// Package report is the wire format: the text document described in the manual's
// REPORT FORMAT section. Nothing in this package talks to the outside world.
//
// Working status: SCAFFOLD. The exact byte-level contract is documented in
// AGENTS_migration.md ("Frozen behaviour") and is pinned by tests against the legacy
// Perl output in src/perl/ once testdata/golden/ exists.
package report

import (
	"sort"
	"strings"
)

// Field names carried in the header. Their spelling is part of the contract.
const (
	FieldArch     = "arch"
	FieldCPU      = "cpu"
	FieldHost     = "host"
	FieldKernel   = "kernel"
	FieldPackager = "packager"
	FieldSite     = "site"
	FieldSystem   = "system"
	FieldTag      = "tag"
	FieldVersion  = "version"
)

// VersionCurrent is the only supported report format version.
const VersionCurrent = "1"

// Report is the data a report is built from. Fields is the header (name -> value);
// Packages is the already-formatted package block body, exactly as the legacy
// $data->{packages} string was: the back-ends join their own lines (and some of them, pkg
// and svmon, embed newlines inside a line), so Render writes it verbatim between the
// separators. See testdata/golden/ for the recorded shapes.
type Report struct {
	Fields   map[string]string
	Packages string
}

// New returns an empty report with the format version set.
func New() *Report {
	return &Report{Fields: map[string]string{FieldVersion: VersionCurrent}}
}

// Set records a header field. Empty values are ignored, mirroring the Perl code, which
// only sets keys it managed to detect.
func (r *Report) Set(name, value string) {
	if value == "" {
		return
	}
	r.Fields[name] = value
}

// Render serialises the report. Header keys are sorted; the package body is written
// verbatim, because the per-packager collectors produce its line endings.
//
// The layout is:
//
//	#\n
//	<name>: <value>\n ... (sorted by name)
//	#\n
//	<packages body, verbatim>
//	#\n
//
// The package block is omitted entirely when the body is empty, as in
// format_report() (src/perl/pakiti-client:326-341).
func (r *Report) Render() string {
	var b strings.Builder
	b.WriteString("#\n")
	keys := make([]string, 0, len(r.Fields))
	for k := range r.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(": ")
		b.WriteString(r.Fields[k])
		b.WriteString("\n")
	}
	if r.Packages != "" {
		b.WriteString("#\n")
		b.WriteString(r.Packages)
		b.WriteString("#\n")
	}
	return b.String()
}
