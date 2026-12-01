// Package version holds build metadata injected at link time.
package version

// Version is the client version. Overridden with
//
//	go build -ldflags "-X github.com/CESNET/pakiti-client/internal/version.Version=3.1.0"
//
// It is the single source of truth for the release: `make check-version` (and therefore
// `make dist`, the RPM spec and the DEB rules, all of which build through this file)
// refuses a changelog or spec whose version disagrees with it.
//
// It stays at the last Perl release until the Go port is declared stable, so anything that
// reads the version sees a value consistent with src/perl/.
var Version = "3.0.5"

// ProtocolVersion is the Pakiti protocol version sent as the "protocol" query parameter.
// It had to be bumped whenever the report format changed; it is intentionally not tied to
// Version.
const ProtocolVersion = "5"
