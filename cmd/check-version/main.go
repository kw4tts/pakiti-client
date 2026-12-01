// Command check-version fails when the packaging repeats a version that disagrees with
// internal/version.Version.
//
// The Go sources are the single source of truth. `make check-version` and the release
// workflow run this; the same check also runs under `go test ./...`
// (TestReleaseVersionsMatchGo), so the usual way to hit it is a red test rather than a
// broken package build.
//
// Run it from the repository root:
//
//	go run ./cmd/check-version
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/CESNET/pakiti-client/internal/version"
)

func main() {
	if bad := version.CheckRelease("."); len(bad) > 0 {
		fmt.Fprintf(os.Stderr, "version drift: internal/version.Version = %q\n", version.Version)
		for _, b := range bad {
			fmt.Fprintf(os.Stderr, "  %s\n", b)
		}
		os.Exit(1)
	}
	fmt.Printf("version %s consistent with %s\n",
		version.Version, strings.Join(version.ReleaseSpots(), ", "))
}
