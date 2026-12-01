package bsdpkg

import "github.com/CESNET/pakiti-client/internal/pkg"

func init() { pkg.Register("pkg", NewBSDPkg) }

// NewBSDPkg returns a packager backed by the given pkg binary.
func NewBSDPkg(r pkg.Runner, path string) pkg.Packager { return &bsdpkg{runner: r, path: path} }

type bsdpkg struct {
	runner pkg.Runner
	path   string
}

// Name implements pkg.Packager.
func (*bsdpkg) Name() string { return "pkg" }

// Packages implements pkg.Packager.
//
// Status: SCAFFOLD.
func (p *bsdpkg) Packages() ([]string, error) {
	return nil, pkg.ErrNotWorking
}
