package rpm

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

// fakeRunner records the argv and returns canned output.
type fakeRunner struct {
	stdout string
	stderr string
	err    error
	gotArg []string
}

func (f *fakeRunner) RunWithStderr(path string, args ...string) ([]byte, []byte, error) {
	f.gotArg = append([]string{path}, args...)
	return []byte(f.stdout), []byte(f.stderr), f.err
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../../testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestMatchesPerlGolden feeds the recorded rpm database through the back-end and compares
// against the block the frozen Perl client produced (testdata/golden/packages-rpm.txt is
// the whole report; the body is what sits between the second and third "#").
func TestMatchesPerlGolden(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "bin/rpm.txt")}
	body, err := NewRPM(r, "/usr/bin/rpm").Packages()
	if err != nil {
		t.Fatal(err)
	}
	want := "#\npackager: rpm\n#\nbash\t0:5.1.8-6.el9\tx86_64\n" +
		"glibc\t0:2.34-60.el9\tx86_64\n" +
		"kernel\t0:5.14.0-70.el9\tx86_64\n" +
		"openssl\t1:3.0.7-24.el9\tx86_64\n" +
		"zsh\t0:5.8-9.el9\tx86_64\n#\n"
	report := "#\npackager: rpm\n#\n" + body + "#\n"
	if report != want {
		t.Fatalf("report =\n%q\nwant\n%q", report, want)
	}
}

func TestInvocation(t *testing.T) {
	r := &fakeRunner{stdout: "a\t0:1-1\tnoarch\n"}
	if _, err := NewRPM(r, "/usr/bin/rpm").Packages(); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/rpm", "-qa", "--queryformat",
		"%{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}\n"}
	if !reflect.DeepEqual(r.gotArg, want) {
		t.Fatalf("argv = %#v want %#v", r.gotArg, want)
	}
}

// A non-zero exit means "try the next packager", not a fatal error: on a host with both
// rpm and dpkg-query the legacy client fell through to dpkg when the rpm database was
// unreadable.
func TestFailureIsNotWorking(t *testing.T) {
	r := &fakeRunner{err: errors.New("exit 1"), stderr: "rpmdb: BDB0113"}
	if _, err := NewRPM(r, "/usr/bin/rpm").Packages(); !errors.Is(err, pkg.ErrNotWorking) {
		t.Fatalf("err = %v, want ErrNotWorking", err)
	}
}

// The legacy substitution required a leading tab ({\t\(none\):}), so a "(none):" after a
// hyphen stays as it is.
func TestParseNoneEpoch(t *testing.T) {
	got := parse("a\t(none):1-(none):2\tnoarch\n")
	want := "a\t0:1-(none):2\tnoarch\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestParseDropsOnlyGpgPubkey(t *testing.T) {
	got := parse("gpg-pubkey\t0:abc-def\tx86_64\ngpg-pubkey\t0:abc-def\tx86_64\nother\t0:1-1\tnoarch\n")
	if got != "other\t0:1-1\tnoarch\n" {
		t.Fatalf("got %q", got)
	}
}

func TestParseSorts(t *testing.T) {
	got := parse("z\t0:1-1\tx\na\t0:1-1\tx\n")
	if got != "a\t0:1-1\tx\nz\t0:1-1\tx\n" {
		t.Fatalf("got %q", got)
	}
	if strings.Count(got, "\n") != 2 {
		t.Fatalf("unexpected line count in %q", got)
	}
}
