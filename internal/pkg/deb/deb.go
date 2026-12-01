package deb

import "github.com/CESNET/pakiti-client/internal/pkg"

func init() { pkg.Register("dpkg-query", NewDeb) }

// NewDeb returns a packager backed by the given dpkg-query binary.
func NewDeb(r pkg.Runner, path string) pkg.Packager { return &deb{runner: r, path: path} }

// showFormat is passed as one argv entry; the legacy code built it with sprintf and shell
// escaping (\\\${...}), which is no longer needed.
const showFormat = "${Status}=${Package}\t${Version}\t${Architecture}"

type deb struct {
	runner pkg.Runner
	path   string
}

// Name implements pkg.Packager.
func (*deb) Name() string { return "dpkg" }

// Packages implements pkg.Packager.
//
// Status: SCAFFOLD.
func (p *deb) Packages() ([]string, error) {
	return nil, pkg.ErrNotWorking
}
