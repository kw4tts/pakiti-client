package collect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CESNET/pakiti-client/internal/report"
)

// golden reads testdata/golden/<name>.txt, the output of the frozen Perl client.
func golden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../testdata/golden", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestGoldenPackageBlocks compares each packager's block, as rendered into a minimal
// report, against the Perl output byte for byte. Only the packager-dependent header fields
// (arch, packager) are filled in; the Perl golden for the pkg case has arch because
// find_system ran first, so it is seeded the same way here.
func TestGoldenPackageBlocks(t *testing.T) {
	files := map[string]string{
		"/fake/rpm -qa --queryformat %{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}\n":       readFixture(t, "bin/rpm.txt"),
		"/fake/dpkg-query -W --showformat=${Status}=${Package}\t${Version}\t${Architecture}\n": readFixture(t, "bin/dpkg-query.txt"),
		"/fake/pkg info": readFixture(t, "bin/pkg.txt"),
		"/fake/svmon -p": readFixture(t, "bin/svmon.txt"),
		"/fake/uname -m": "amd64\n",
	}

	cases := []struct {
		golden   string
		packager string
		command  string
		seedArch bool
	}{
		{"packages-rpm.txt", "rpm", "rpm", false},
		{"packages-dpkg.txt", "dpkg", "dpkg-query", false},
		{"packages-pkg.txt", "pkg", "pkg", true},
	}

	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			h := &fakeHost{stdout: map[string]string{}, files: map[string]string{}}
			for k, v := range files {
				h.stdout[k] = v
			}
			cmds := map[string]string{c.command: "/fake/" + c.command}
			arch := ""
			if c.seedArch {
				arch = "amd64"
			}
			name, body, err := packages(h, Options{Commands: cmds}, arch)
			if err != nil {
				t.Fatal(err)
			}
			if name != c.packager {
				t.Fatalf("packager = %q want %q", name, c.packager)
			}
			r := &report.Report{Fields: map[string]string{}}
			if c.seedArch {
				r.Set(report.FieldArch, arch)
			}
			r.Set(report.FieldPackager, name)
			r.Packages = body
			if got, want := r.Render(), golden(t, c.golden); got != want {
				t.Fatalf("report =\n%q\nwant\n%q", got, want)
			}
		})
	}

	t.Run("packages-svmon.txt", func(t *testing.T) {
		h := &fakeHost{
			stdout: map[string]string{"/fake/svmon -p": files["/fake/svmon -p"]},
			files:  map[string]string{},
		}
		name, body, err := packages(h, Options{SvmonReport: true, Commands: map[string]string{"svmon": "/fake/svmon"}}, "")
		if err != nil {
			t.Fatal(err)
		}
		r := &report.Report{Fields: map[string]string{}}
		r.Set(report.FieldPackager, name)
		r.Packages = body
		if got, want := r.Render(), golden(t, "packages-svmon.txt"); got != want {
			t.Fatalf("report =\n%q\nwant\n%q", got, want)
		}
	})
}
