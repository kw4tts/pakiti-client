// Package version holds build metadata injected at link time.
package version

// Version is the client version. Overridden with
//
//	go build -ldflags "-X github.com/CESNET/pakiti-client/internal/version.Version=3.1.0"
//
// The default is the last Perl release so that, until the Go port is declared stable,
// anything that reads the version sees a value consistent with src/perl/.
var Version = "3.0.5"

// ProtocolVersion is the Pakiti protocol version sent as the "protocol" query parameter.
// It had to be bumped whenever the report format changed; it is intentionally not tied to
// Version.
const ProtocolVersion = "5"
