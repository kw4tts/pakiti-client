package version

import (
	"bufio"
	"os"
	"regexp"
)

// releaseSpots are the places that repeat Version and would silently drift from it: the
// RPM spec, the DEB changelog and the Makefile default. The Go sources are the source of
// truth; everything else is checked against them.
var releaseSpots = []struct {
	path string
	re   *regexp.Regexp
}{
	{"packaging/rpm/pakiti-client.spec", regexp.MustCompile(`^Version:\s*(\S+)\s*$`)},
	{"packaging/deb/debian/changelog", regexp.MustCompile(`^pakiti-client[ \t]*\(([0-9.]+)`)}, // upstream part of "3.0.5-1"
	{"Makefile", regexp.MustCompile(`^VERSION\s*\?=\s*(\S+)\s*$`)},
}

// CheckRelease parses the given files (paths relative to the repository root) and reports
// every version declaration that does not equal Version.
//
// It replicates what `make check-version` used to do with sed, but in one place: the test
// suite runs it so a stale spec or changelog fails `go test`, not a later package build.
func CheckRelease(root string) []string {
	var mismatches []string
	for _, spot := range releaseSpots {
		f, err := os.Open(root + "/" + spot.path)
		if err != nil {
			mismatches = append(mismatches, spot.path+": "+err.Error())
			continue
		}
		sc := bufio.NewScanner(f)
		found := false
		for sc.Scan() {
			m := spot.re.FindStringSubmatch(sc.Text())
			if m == nil {
				continue
			}
			found = true
			if m[1] != Version {
				mismatches = append(mismatches, spot.path+": "+m[1]+" (want "+Version+")")
			}
			break
		}
		f.Close()
		if !found {
			mismatches = append(mismatches, spot.path+": no version line")
		}
	}
	return mismatches
}

// ReleaseSpots lists the checked files, for error messages.
func ReleaseSpots() []string {
	paths := make([]string, 0, len(releaseSpots))
	for _, spot := range releaseSpots {
		paths = append(paths, spot.path)
	}
	return paths
}
