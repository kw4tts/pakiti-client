// Package pkg defines the interface the four package-list back-ends implement, and the
// selection logic that replaces the if/else chain in find_packages
// (src/perl/pakiti-client:237-320).
//
// Selection order in the legacy code, which the report's "packager" header exposes and
// therefore must be preserved:
//
//	--svmonreport (or -s)  -> svmon
//	rpm exists             -> rpm, and if `rpm -qa` fails, fall through to dpkg
//	dpkg-query exists      -> dpkg
//	pkg exists             -> pkg
//	otherwise              -> error "package manager unknown or not working properly"
//
// Note the fall-through: a machine with both rpm and dpkg-query installed reports dpkg
// packages if the rpm database is unreadable, not an error.
//
// Each back-end lives in its own sub-package together with its parsing rules, and registers
// itself from init() via Register. The alternative (this package importing all four and
// choosing between them) creates an import cycle because the back-ends need Runner and
// Packager from here.
package pkg

import (
	"errors"
	"fmt"
	"sort"
)

// Runner executes external commands; tests substitute a fake.
type Runner interface {
	Run(path string, args ...string) (stdout []byte, stderr []byte, err error)
}

// Packager turns the host's package database into report lines.
type Packager interface {
	// Name is the value written to the "packager" header field.
	Name() string
	// Packages returns the package lines, already sorted as the legacy client sorted
	// them. Returning ErrNotWorking makes selection try the next candidate.
	Packages() ([]string, error)
}

// ErrNotWorking signals that this packager's command exists but did not produce usable
// output, so selection should try the next candidate.
var ErrNotWorking = errors.New("packager not working")

// constructor builds a packager for a given command path.
type constructor func(r Runner, path string) Packager

// registry maps the command whose presence selects a packager to its constructor.
var registry = map[string]constructor{}

// Register makes a packager available. It is meant for init() functions in sub-packages
// and panics on duplicate registration, which is a programming error.
func Register(command string, c constructor) {
	if _, dup := registry[command]; dup {
		panic(fmt.Sprintf("pkg: duplicate packager registration for %q", command))
	}
	registry[command] = c
}

// order is the command order the legacy client used (before svmon).
var order = []string{"rpm", "dpkg-query", "pkg"}

// Candidates returns the packagers to try, in order, given the resolved command paths. An
// empty path means the command is absent.
func Candidates(r Runner, cmds map[string]string, svmonReport bool) []Packager {
	if svmonReport {
		if c, ok := registry["svmon"]; ok {
			if path := cmds["svmon"]; path != "" {
				return []Packager{c(r, path)}
			}
		}
		return nil
	}
	var out []Packager
	for _, command := range order {
		c, ok := registry[command]
		if !ok {
			continue
		}
		if path := cmds[command]; path != "" {
			out = append(out, c(r, path))
		}
	}
	return out
}

// Select returns the first candidate that produces packages, mirroring the fall-through in
// legacy find_packages.
func Select(r Runner, cmds map[string]string, svmonReport bool) (Packager, []string, error) {
	var lastErr error
	for _, p := range Candidates(r, cmds, svmonReport) {
		pkgs, err := p.Packages()
		if err == nil && len(pkgs) > 0 {
			return p, pkgs, nil
		}
		if err != nil && !errors.Is(err, ErrNotWorking) {
			return nil, nil, err
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		return nil, nil, lastErr
	}
	return nil, nil, errors.New("pakiti-client: package manager unknown or not working properly")
}

// Registered returns the registered command names, sorted; used by tests.
func Registered() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
