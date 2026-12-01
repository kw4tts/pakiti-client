package rpm

import "github.com/CESNET/pakiti-client/internal/pkg"

func init() { pkg.Register("rpm", NewRPM) }

// NewRPM returns a packager backed by the given rpm binary.
func NewRPM(r pkg.Runner, path string) pkg.Packager { return &rpm{runner: r, path: path} }

// queryFormat is passed as a single argv entry, so the shell no longer sees it.
const queryFormat = `%{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}`

type rpm struct {
	runner pkg.Runner
	path   string
}

// Name implements pkg.Packager.
func (*rpm) Name() string { return "rpm" }

// Packages implements pkg.Packager.
//
// Status: SCAFFOLD. Arguments and post-processing (documented in the package comment) are
// pinned by testdata fixtures once captured from the Perl client.
func (p *rpm) Packages() ([]string, error) {
	return nil, pkg.ErrNotWorking
}
