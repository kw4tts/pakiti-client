package report_test

import (
	"testing"

	"github.com/CESNET/pakiti-client/internal/report"
)

func TestRender(t *testing.T) {
	r := report.New()
	r.Set(report.FieldHost, "testhost")
	r.Set(report.FieldArch, "x86_64")
	r.Set(report.FieldSystem, "Fedora Linux 39")
	r.Packages = []string{"bash\t0:5.2.26-1.fc39\tx86_64", "zlib\t0:1.3-1.fc39\tx86_64"}

	got := r.Render()
	want := "#\n" +
		"arch: x86_64\n" +
		"host: testhost\n" +
		"system: Fedora Linux 39\n" +
		"version: 1\n" +
		"#\n" +
		"bash\t0:5.2.26-1.fc39\tx86_64\n" +
		"zlib\t0:1.3-1.fc39\tx86_64\n" +
		"#\n"

	if got != want {
		t.Fatalf("report mismatch\n got:\n%q\nwant:\n%q", got, want)
	}
}

func TestRenderNoPackages(t *testing.T) {
	r := report.New()
	r.Set(report.FieldHost, "h")
	// With no package block only two separators are written, as in the Perl code.
	want := "#\nhost: h\nversion: 1\n"
	if got := r.Render(); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestOverrideSiteReplaces(t *testing.T) {
	in := "#\nsite: old\nhost: h\nversion: 1\n#\na\t1\tx\n#\n"
	got := report.OverrideSite(in, "new")
	want := "#\nsite: new\nhost: h\nversion: 1\n#\na\t1\tx\n#\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestOverrideSiteInsertsWhenAbsent(t *testing.T) {
	in := "#\nhost: h\nversion: 1\n#\na\t1\tx\n#\n"
	got := report.OverrideSite(in, "new")
	want := "#\nhost: h\nversion: 1\nsite: new\n#\na\t1\tx\n#\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestOverrideSiteLeadingWhitespace(t *testing.T) {
	// The Perl version split on ":" without trimming and missed this line.
	in := "#\n  site: old\nhost: h\n#\n"
	got := report.OverrideSite(in, "new")
	want := "#\nsite: new\nhost: h\n#\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// TestOverrideSiteIdempotent pins the Perl quirk that every matching site line in the header
// is replaced, so a report that already has the value is unchanged.
func TestOverrideSiteIdempotent(t *testing.T) {
	in := "#\nsite: new\n#\n"
	if got := report.OverrideSite(report.OverrideSite(in, "new"), "new"); got != in {
		t.Fatalf("got %q want %q", got, in)
	}
}
