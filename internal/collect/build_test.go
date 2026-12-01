package collect

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHost implements System from in-memory tables.
type fakeHost struct {
	stdout map[string]string // key: path + " " + args joined by " "
	stderr map[string]string
	files  map[string]string
	errs   map[string]error
}

func (h *fakeHost) key(path string, args []string) string {
	return path + " " + strings.Join(args, " ")
}

func (h *fakeHost) Run(path string, args ...string) ([]byte, error) {
	k := h.key(path, args)
	if err, ok := h.errs[k]; ok {
		return []byte(h.stdout[k]), err
	}
	out, ok := h.stdout[k]
	if !ok {
		return nil, errors.New("unexpected command: " + k)
	}
	return []byte(out), nil
}

func (h *fakeHost) RunWithStderr(path string, args ...string) ([]byte, []byte, error) {
	k := h.key(path, args)
	err := h.errs[k]
	out, ok := h.stdout[k]
	if !ok && err == nil {
		return nil, nil, errors.New("unexpected command: " + k)
	}
	return []byte(out), []byte(h.stderr[k]), err
}

func (h *fakeHost) ReadFile(path string) ([]byte, error) {
	v, ok := h.files[path]
	if !ok {
		return nil, os.ErrNotExist
	}
	return []byte(v), nil
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// rhelHost is a Red Hat-shaped host reporting the fixture rpm database.
func rhelHost(t *testing.T) *fakeHost {
	return &fakeHost{
		stdout: map[string]string{
			"/fake/uname -r":        "5.14.0-70.el9.x86_64\n",
			"/fake/uname -m":        "x86_64\n",
			"/fake/hostname --fqdn": "testhost.example.org\n",
			"/fake/rpm -qa --queryformat %{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}\n": readFixture(t, "bin/rpm.txt"),
		},
		files: map[string]string{
			"/proc/cpuinfo":       "model name\t: Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz\n",
			"/etc/redhat-release": "Red Hat Enterprise Linux release 9.3 (Plow)\n",
			"/etc/os-release":     readFixture(t, "release/os-release.rhel.txt"),
		},
	}
}

func commands() map[string]string {
	return map[string]string{
		"uname":       "/fake/uname",
		"hostname":    "/fake/hostname",
		"rpm":         "/fake/rpm",
		"dpkg-query":  "",
		"pkg":         "",
		"svmon":       "",
		"lsb_release": "",
		"openssl":     "",
	}
}

func TestBuildRedHat(t *testing.T) {
	r, err := Build(rhelHost(t), Options{
		Site:     "testsite",
		Tag:      "testtag",
		Commands: commands(),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "#\n" +
		"arch: x86_64\n" +
		"cpu: Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz\n" +
		"host: testhost.example.org\n" +
		"kernel: 5.14.0-70.el9.x86_64\n" +
		"packager: rpm\n" +
		"site: testsite\n" +
		"system: Red Hat Enterprise Linux release 9.3 (Plow)\n" +
		"tag: testtag\n" +
		"version: 1\n" +
		"#\n" +
		"bash\t0:5.1.8-6.el9\tx86_64\n" +
		"glibc\t0:2.34-60.el9\tx86_64\n" +
		"kernel\t0:5.14.0-70.el9\tx86_64\n" +
		"openssl\t1:3.0.7-24.el9\tx86_64\n" +
		"zsh\t0:5.8-9.el9\tx86_64\n" +
		"#\n"
	if got := r.Render(); got != want {
		t.Fatalf("report =\n%s\nwant\n%s", got, want)
	}
}

// A broken rpm database falls through to dpkg-query, and the packager field follows.
func TestBuildFallsThroughToDpkg(t *testing.T) {
	h := rhelHost(t)
	delete(h.stdout, "/fake/rpm -qa --queryformat %{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}\n")
	h.errs = map[string]error{
		"/fake/rpm -qa --queryformat %{NAME}\t%{EPOCH}:%{VERSION}-%{RELEASE}\t%{ARCH}\n": errors.New("exit 1"),
	}
	h.stdout["/fake/dpkg-query -W --showformat=${Status}=${Package}\t${Version}\t${Architecture}\n"] = readFixture(t, "bin/dpkg-query.txt")

	o := Options{Commands: commands()}
	o.Commands["dpkg-query"] = "/fake/dpkg-query"
	r, err := Build(h, o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Fields["packager"] != "dpkg" {
		t.Fatalf("packager = %q", r.Fields["packager"])
	}
	if got, want := strings.Count(r.Packages, "\n"), 3; got != want {
		t.Fatalf("%d package lines, want %d: %q", got, want, r.Packages)
	}
}

func TestBuildSvmon(t *testing.T) {
	h := rhelHost(t)
	h.stdout["/fake/svmon -p"] = readFixture(t, "bin/svmon.txt")
	o := Options{SvmonReport: true, Commands: commands()}
	o.Commands["svmon"] = "/fake/svmon"
	r, err := Build(h, o)
	if err != nil {
		t.Fatal(err)
	}
	got := r.Packages
	want := "{[ping\tAIX\tping\tping_interval=30\n]\n[snmpd\tAIX\tsnmpd\tsnmpd_maxsize=1024\n]\n}"
	if got != want {
		t.Fatalf("svmon block = %q want %q", got, want)
	}
}

func TestBuildUnknownOS(t *testing.T) {
	h := rhelHost(t)
	h.files = map[string]string{"/proc/cpuinfo": "model name\t: x\n"}
	_, err := Build(h, Options{Commands: commands()})
	if err == nil || !strings.Contains(err.Error(), "unknown operating system") {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildUnknownHost(t *testing.T) {
	h := rhelHost(t)
	delete(h.stdout, "/fake/hostname --fqdn")
	_, err := Build(h, Options{Commands: commands()})
	if err == nil || !strings.Contains(err.Error(), "unknown host name") {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildSvmonWithoutCommand(t *testing.T) {
	_, err := Build(rhelHost(t), Options{SvmonReport: true, Commands: commands()})
	if err == nil || !strings.Contains(err.Error(), "svmon command is not available") {
		t.Fatalf("err = %v", err)
	}
}
