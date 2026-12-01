package bsdpkg

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

type fakeRunner struct {
	stdout string
	err    error
}

func (f *fakeRunner) RunWithStderr(string, ...string) ([]byte, []byte, error) {
	return []byte(f.stdout), nil, f.err
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../../testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestMatchesPerlGolden compares against testdata/golden/packages-pkg.txt. Note the two
// physical lines per package: the trailing newline of `pkg info` survives the substitution
// and the arch column is appended after it — a quirk the Perl client has always had.
func TestMatchesPerlGolden(t *testing.T) {
	p := NewBSDPkg(&fakeRunner{stdout: fixture(t, "bin/pkg.txt")}, "/usr/sbin/pkg")
	p.(*bsdpkg).SetArch("amd64")

	body, err := p.Packages()
	if err != nil {
		t.Fatal(err)
	}
	want := "#\narch: amd64\npackager: pkg\n#\n" +
		"bash\t5.2.15\n\tamd64\n" +
		"ca_root_nss\t3.93\n\tamd64\n" +
		"zsh\t5.9_1\n\tamd64\n#\n"
	if "#\narch: amd64\npackager: pkg\n#\n"+body+"#\n" != want {
		t.Fatalf("body = %q\nwant %q", body, want)
	}
}

// The architecture column is the host architecture, not the package's.
func TestArchIsTheHostArchitecture(t *testing.T) {
	p := NewBSDPkg(&fakeRunner{stdout: "zsh-5.9  The Z shell\n"}, "/usr/sbin/pkg")
	p.(*bsdpkg).SetArch("amd64")
	got, err := p.Packages()
	if err != nil {
		t.Fatal(err)
	}
	if got != "zsh\t5.9\n\tamd64\n" {
		t.Fatalf("got %q", got)
	}
}

// Without SetArch the column is the placeholder rather than empty.
func TestMissingArchPlaceholder(t *testing.T) {
	p := NewBSDPkg(&fakeRunner{stdout: "zsh-5.9  The Z shell\n"}, "/usr/sbin/pkg")
	got, err := p.Packages()
	if err != nil {
		t.Fatal(err)
	}
	if got != "zsh\t5.9\n\tunknown\n" {
		t.Fatalf("got %q", got)
	}
}

func TestFailureIsNotWorking(t *testing.T) {
	p := NewBSDPkg(&fakeRunner{err: errors.New("exit 1")}, "/usr/sbin/pkg")
	if _, err := p.Packages(); !errors.Is(err, pkg.ErrNotWorking) {
		t.Fatalf("err = %v, want ErrNotWorking", err)
	}
}

// s{-([0-9])} matches leftmost, so for a hyphenated name it is the version separator that
// is replaced and the name keeps its hyphens.
func TestParseReplacesOnlyFirstVersionHyphen(t *testing.T) {
	got := parse("p5-Digest-SHA-5.85  desc\n", "amd64")
	if got != "p5-Digest-SHA\t5.85\n\tamd64\n" {
		t.Fatalf("got %q", got)
	}
}
