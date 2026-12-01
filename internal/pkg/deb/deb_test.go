package deb

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/CESNET/pakiti-client/internal/pkg"
)

type fakeRunner struct {
	stdout string
	err    error
	gotArg []string
}

func (f *fakeRunner) RunWithStderr(path string, args ...string) ([]byte, []byte, error) {
	f.gotArg = append([]string{path}, args...)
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

// TestMatchesPerlGolden compares against testdata/golden/packages-dpkg.txt.
func TestMatchesPerlGolden(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "bin/dpkg-query.txt")}
	body, err := NewDeb(r, "/usr/bin/dpkg-query").Packages()
	if err != nil {
		t.Fatal(err)
	}
	want := "#\npackager: dpkg\n#\n" +
		"bash\t5.1-2+b3\tamd64\n" +
		"openssl\t3.0.11-1~deb12u2\tamd64\n" +
		"zsh\t5.8-6+b3\tamd64\n#\n"
	if "#\npackager: dpkg\n#\n"+body+"#\n" != want {
		t.Fatalf("body = %q want %q", body, want)
	}
}

func TestInvocation(t *testing.T) {
	r := &fakeRunner{stdout: "install ok installed=a\t1\tall\n"}
	if _, err := NewDeb(r, "/usr/bin/dpkg-query").Packages(); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/dpkg-query", "-W", "--showformat=${Status}=${Package}\t${Version}\t${Architecture}\n"}
	if !reflect.DeepEqual(r.gotArg, want) {
		t.Fatalf("argv = %#v want %#v", r.gotArg, want)
	}
}

func TestFailureIsNotWorking(t *testing.T) {
	r := &fakeRunner{err: errors.New("exit 2")}
	if _, err := NewDeb(r, "/usr/bin/dpkg-query").Packages(); !errors.Is(err, pkg.ErrNotWorking) {
		t.Fatalf("err = %v, want ErrNotWorking", err)
	}
}

// The legacy s{^.+?=}{} was non-greedy, so it removed only the Status= field and left any
// later '=' intact. Only "install ok installed" survives.
func TestParseFiltersAndStrips(t *testing.T) {
	in := "install ok installed=a=1=1\t1\tall\n" +
		"deinstall ok config-files=old\t1.0\tall\n" +
		"hold ok installed=held\t2.0\tall\n"
	got := parse(in)
	if got != "a=1=1\t1\tall\n" {
		t.Fatalf("got %q", got)
	}
}
