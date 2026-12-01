package osdetect

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const fixtures = "../../testdata/release/"

// host is a fake file table: any path not in files does not exist.
type host map[string]string

func (h host) Files(path string) ([]byte, bool) {
	v, ok := h[path]
	if !ok {
		return nil, false
	}
	return []byte(v), true
}

// files adapts a table to the Files function type.
func (h host) files() Files { return h.Files }

// fixture builds a file table from testdata/release/<name>.txt pairs.
func fixture(t *testing.T, pairs ...string) host {
	t.Helper()
	h := host{}
	for i := 0; i+1 < len(pairs); i += 2 {
		data, err := os.ReadFile(filepath.Join(fixtures, pairs[i+1]))
		if err != nil {
			t.Fatal(err)
		}
		h[pairs[i]] = string(data)
	}
	return h
}

func unameFixed(values map[string]string) Uname {
	return func(flag string) (string, error) {
		if v, ok := values[flag]; ok {
			return v, nil
		}
		return "", errors.New("unsupported flag")
	}
}

func TestDetect(t *testing.T) {
	lsb := func(values map[string]string) LSBRelease {
		return func(flag string) (string, error) { return values[flag], nil }
	}

	cases := []struct {
		name  string
		probe Probes
		want  string
	}{
		{
			name:  "redhat-release wins over os-release",
			probe: Probes{Files: fixture(t, "/etc/redhat-release", "redhat-release.txt", "/etc/os-release", "os-release.rhel.txt").files()},
			want:  "Red Hat Enterprise Linux release 9.3 (Plow)",
		},
		{
			name:  "fedora-release",
			probe: Probes{Files: fixture(t, "/etc/fedora-release", "fedora-release.txt").files()},
			want:  "Fedora release 39 (Thirty Nine)",
		},
		{
			name:  "os-release fedora",
			probe: Probes{Files: fixture(t, "/etc/os-release", "os-release.fedora.txt").files()},
			want:  "Fedora Linux 39",
		},
		{
			name:  "os-release rhel",
			probe: Probes{Files: fixture(t, "/etc/os-release", "os-release.rhel.txt").files()},
			want:  "Red Hat Enterprise Linux 9.3",
		},
		{
			name:  "os-release debian",
			probe: Probes{Files: fixture(t, "/etc/os-release", "os-release.debian.txt").files()},
			want:  "Debian GNU/Linux 12",
		},
		{
			name:  "SuSE-release",
			probe: Probes{Files: fixture(t, "/etc/SuSE-release", "SuSE-release.txt").files()},
			want:  "openSUSE Leap 15.5",
		},
		{
			name: "freebsd-update.conf uses uname -rs",
			probe: Probes{
				Files: host{"/etc/freebsd-update.conf": ""}.files(),
				Uname: unameFixed(map[string]string{"-rs": "FreeBSD 13.2-RELEASE\n"}),
			},
			want: "FreeBSD 13.2-RELEASE",
		},
		{
			name: "mygate uses uname -rsv",
			probe: Probes{
				Files: host{"/etc/mygate": ""}.files(),
				Uname: unameFixed(map[string]string{"-rsv": "OpenBSD 7.4 GENERIC#1\n"}),
			},
			want: "OpenBSD 7.4 GENERIC#1",
		},
		{
			name: "lsb_release",
			probe: Probes{
				Files: host{}.files(),
				LSBRelease: lsb(map[string]string{
					"-i": "Distributor ID:\tUbuntu\n",
					"-r": "Release:\t22.04\n",
				}),
			},
			want: "Ubuntu 22.04",
		},
		{
			name: "lsb_release with only one field does not match",
			probe: Probes{
				Files:      host{}.files(),
				LSBRelease: lsb(map[string]string{"-i": "Distributor ID:\tUbuntu\n"}),
			},
			want: "",
		},
		{
			name:  "nothing matches",
			probe: Probes{Files: host{}.files()},
			want:  "",
		},
		{
			name: "an empty release file falls through to os-release",
			probe: Probes{Files: host{
				"/etc/redhat-release": "   \n",
				"/etc/os-release":     "NAME=X\nVERSION_ID=1\n",
			}.files()},
			want: "X 1",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.probe.Detect()
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}
			if got != c.want {
				t.Fatalf("Detect = %q want %q", got, c.want)
			}
		})
	}
}

// A FreeBSD-shaped host without uname cannot be described, and the legacy client died
// rather than writing a half-filled report.
func TestDetectFreeBSDWithoutUname(t *testing.T) {
	_, err := (Probes{Files: host{"/etc/freebsd-update.conf": ""}.files()}).Detect()
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestParseOSReleaseQuirks(t *testing.T) {
	cases := []struct{ in, name, version string }{
		// Every quote is deleted, not just the outer pair.
		{`NAME="A B"` + "\n" + `VERSION_ID="1"`, "A B", "1"},
		// A value may contain '=': Perl split on every '=', so a three-field line
		// contributes nothing at all.
		{"NAME=x\nVERSION_ID=1=2", "x", ""},
		// Lines without '=' are ignored, and the last key wins.
		{"# comment\nNAME=first\nNAME=second\n", "second", ""},
		// Whitespace around the '=' means the key is "NAME " and the pair is ignored.
		{"NAME = spaced \n", "", ""},
		// No trimming happens anywhere in the parser.
		{"NAME= spaced \n", " spaced ", ""},
	}
	for _, c := range cases {
		name, version := parseOSRelease(c.in)
		if name != c.name || version != c.version {
			t.Errorf("parseOSRelease(%q) = (%q,%q) want (%q,%q)", c.in, name, version, c.name, c.version)
		}
	}
}
