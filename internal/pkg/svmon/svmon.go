package svmon

import "github.com/CESNET/pakiti-client/internal/pkg"

func init() { pkg.Register("svmon", NewSvmon) }

// NewSvmon returns a packager backed by the given svmon binary.
func NewSvmon(r pkg.Runner, path string) pkg.Packager { return &svmon{runner: r, path: path} }

type svmon struct {
	runner pkg.Runner
	path   string
}

// Name implements pkg.Packager.
func (*svmon) Name() string { return "svmon" }

// Packages implements pkg.Packager.
//
// Status: SCAFFOLD.
func (p *svmon) Packages() ([]string, error) {
	return nil, pkg.ErrNotWorking
}
