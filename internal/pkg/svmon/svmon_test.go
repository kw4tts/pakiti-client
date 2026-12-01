package svmon

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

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

// TestMatchesPerlGolden compares against testdata/golden/packages-svmon.txt. The newline
// of each svmon line lands inside the brackets, and the closing brace is glued to the last
// "]": that is what list-context qx() plus "[".$line."]\n" produced.
func TestMatchesPerlGolden(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "bin/svmon.txt")}
	body, err := NewSvmon(r, "/usr/bin/svmon").Packages()
	if err != nil {
		t.Fatal(err)
	}
	want := "#\npackager: svmon\n#\n" +
		"{[ping\tAIX\tping\tping_interval=30\n]\n" +
		"[snmpd\tAIX\tsnmpd\tsnmpd_maxsize=1024\n]\n}#\n"
	if "#\npackager: svmon\n#\n"+body+"#\n" != want {
		t.Fatalf("body = %q\nwant %q", body, want)
	}
	if !reflect.DeepEqual(r.gotArg, []string{"/usr/bin/svmon", "-p"}) {
		t.Fatalf("argv = %#v", r.gotArg)
	}
}

// A failing svmon is fatal in the legacy client (it died rather than falling through), so
// it must not be reported as ErrNotWorking.
func TestFailureIsFatal(t *testing.T) {
	p := NewSvmon(&fakeRunner{err: errors.New("exit 1"), stderr: "svmon: not found"}, "/usr/bin/svmon")
	_, err := p.Packages()
	if err == nil {
		t.Fatal("expected an error")
	}
	if errors.Is(err, pkg.ErrNotWorking) {
		t.Fatalf("err = %v, must not be ErrNotWorking", err)
	}
	if !strings.Contains(err.Error(), "svmon: not found") {
		t.Fatalf("err does not carry stderr: %v", err)
	}
}

// Empty output means no packages: no braces, so selection falls through.
func TestEmptyOutput(t *testing.T) {
	got, err := NewSvmon(&fakeRunner{stdout: ""}, "/usr/bin/svmon").Packages()
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}
