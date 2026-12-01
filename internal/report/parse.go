// Package report: parsing a previously written report, used by --input and by --site
// rewriting.
//
// The legacy code does not really parse the report: it walks lines, counts the "#"
// separators, and replaces the "site:" line inside the first block, or inserts one at the
// end of the header when absent (src/perl/pakiti-client:525-553). This package reproduces
// that, without the whitespace bug.
package report

import "strings"

// OverrideSite rewrites the site header field of an existing report.
//
// The Perl version split header lines on ":" without trimming, so a header line with
// leading whitespace ("  site: x") did not match and was left as-is. Here the key is
// trimmed, so the original line is replaced and never duplicated.
func OverrideSite(report, site string) string {
	lines := strings.Split(report, "\n")
	out := make([]string, 0, len(lines)+1)
	hashes := 0
	recorded := false
	for _, line := range lines {
		switch {
		case line == "#":
			hashes++
			if hashes == 2 && !recorded {
				out = append(out, "site: "+site)
				recorded = true
			}
			out = append(out, line)
		case hashes == 1:
			if key, _, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(key) == FieldSite {
				out = append(out, "site: "+site)
				recorded = true
				continue
			}
			out = append(out, line)
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
