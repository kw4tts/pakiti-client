package pkg

import (
	"errors"
	"testing"
)

// fakePackager is configurable so the selection rules can be exercised without the real
// back-ends.
type fakePackager struct {
	name string
	body string
	err  error
}

func (f *fakePackager) Name() string              { return f.name }
func (f *fakePackager) Packages() (string, error) { return f.body, f.err }

func TestPickFirstWorking(t *testing.T) {
	a := &fakePackager{name: "a", body: "from-a\n"}
	b := &fakePackager{name: "b", body: "from-b\n"}
	p, body, err := pick([]Packager{a, b}, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "a" || body != "from-a\n" {
		t.Fatalf("picked %s %q", p.Name(), body)
	}
}

// The legacy fall-through: a broken rpm database means dpkg-query is consulted.
func TestPickFallsThroughOnNotWorking(t *testing.T) {
	a := &fakePackager{name: "rpm", err: ErrNotWorking}
	b := &fakePackager{name: "dpkg", body: "from-dpkg\n"}
	p, body, err := pick([]Packager{a, b}, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "dpkg" || body != "from-dpkg\n" {
		t.Fatalf("picked %s %q", p.Name(), body)
	}
}

// A fatal error stops selection immediately; it is not treated as "try the next one".
func TestPickStopsOnFatalError(t *testing.T) {
	boom := &Error{Msg: "boom"}
	a := &fakePackager{name: "svmon", err: boom}
	b := &fakePackager{name: "rpm", body: "from-rpm\n"}
	if _, _, err := pick([]Packager{a, b}, "amd64"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
}

// An empty successful result is not "working": the legacy code checked @output as well as
// $?, so a packager that produces nothing falls through too.
func TestPickSkipsEmptyResult(t *testing.T) {
	a := &fakePackager{name: "rpm"}
	b := &fakePackager{name: "dpkg", body: "x\n"}
	p, _, err := pick([]Packager{a, b}, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "dpkg" {
		t.Fatalf("picked %s", p.Name())
	}
}

func TestPickNoCandidates(t *testing.T) {
	_, _, err := pick(nil, "amd64")
	if err == nil || err.Error() != "pakiti-client: package manager unknown or not working properly" {
		t.Fatalf("err = %v", err)
	}
}

func TestPickAllNotWorking(t *testing.T) {
	if _, _, err := pick([]Packager{&fakePackager{err: ErrNotWorking}}, "amd64"); !errors.Is(err, ErrNotWorking) {
		t.Fatalf("err = %v, want ErrNotWorking", err)
	}
}

// archAware records SetArch, proving pick hands the machine architecture to packagers that
// embed it (only pkg does).
type archAware struct{ got string }

func (a *archAware) Name() string              { return "arch" }
func (a *archAware) Packages() (string, error) { return a.got, nil }
func (a *archAware) SetArch(arch string)       { a.got = arch }

func TestPickPassesArch(t *testing.T) {
	a := &archAware{}
	_, body, err := pick([]Packager{a}, "s390x")
	if err != nil {
		t.Fatal(err)
	}
	if body != "s390x" {
		t.Fatalf("arch = %q", body)
	}
}
