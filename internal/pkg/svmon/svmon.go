// Package svmon reproduces the --svmonreport branch of find_packages
// (src/perl/pakiti-client:242-259).
//
// On AIX, `svmon -p` lists processes in the shape
//
//	Site[/t]Endpoint[\t]OS[\t]Component[\t]CfgParameter
//
// and the legacy client wrapped each line in brackets, wrapped the whole body in braces,
// and sent the result in place of the package list, unsorted.
//
// The byte layout is a consequence of list-context qx(): every element keeps its trailing
// newline, and "[".$line."]\n" puts that newline inside the brackets, so each entry spans
// two physical lines and the entries are joined by the explicit "\n":
//
//	{[line
//	][line
//	]}
//
// That is what testdata/golden/packages-svmon.txt records, and it is reproduced verbatim.
package svmon

import (
	"strings"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

func init() { pkg.Register("svmon", NewSvmon) }

// NewSvmon returns a packager backed by the given svmon binary.
func NewSvmon(r pkg.Runner, path string) pkg.Packager { return &svmon{runner: r, path: path} }

type svmon struct {
	runner pkg.Runner
	path   string
}

// Name implements pkg.Packager.
func (*svmon) Name() string { return "svmon" }

// Packages implements pkg.Packager. The legacy code died with
// "Failed to execute the command" when svmon failed, rather than falling through, so a
// failure is reported as a hard error here too.
func (p *svmon) Packages() (string, error) {
	stdout, stderr, err := p.runner.RunWithStderr(p.path, "-p")
	if err != nil {
		if msg := strings.TrimSpace(string(stderr)); msg != "" {
			return "", &pkg.Error{Msg: "pakiti-client: failed to execute " + p.path + ": " + msg}
		}
		return "", err
	}
	return parse(string(stdout)), nil
}

// parse wraps the output lines the way list-context qx() plus "[".$line."]\n" did. An
// empty output means no packages: the legacy code only built the block when @output was
// non-empty, so no braces are emitted.
func parse(output string) string {
	if output == "" {
		return ""
	}
	lines := strings.SplitAfter(output, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var b strings.Builder
	b.WriteString("{")
	for _, line := range lines {
		b.WriteString("[")
		b.WriteString(line)
		b.WriteString("]\n")
	}
	b.WriteString("}")
	return b.String()
}
