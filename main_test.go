package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CESNET/pakiti-client/internal/opts"
	"github.com/CESNET/pakiti-client/internal/version"
)

const sampleReport = "#\nsite: old\nhost: h\nversion: 1\n#\nbash\t0:5-1\tx86_64\n#\n"

// writeInput writes a report fixture and returns its path.
func writeInput(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// roundTripFunc substitutes the HTTP transport, so no listener is needed.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func okClient(body string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
		}, nil
	})}
}

// TestRunStatusLinesGoToStdout pins the divergence from the Perl client, which wrote
// "report successfully sent/printed/written" to STDERR when STDERR was a terminal: the
// status lines belong on stdout, and stderr stays empty on success.
func TestRunStatusLinesGoToStdout(t *testing.T) {
	t.Run("sent", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		o := &opts.Options{Input: writeInput(t, sampleReport), URL: "http://h/receiver"}

		if err := run(o, okClient("OK"), &stdout, &stderr); err != nil {
			t.Fatal(err)
		}
		if got, want := stdout.String(), "OK\nreport successfully sent\n"; got != want {
			t.Fatalf("stdout = %q want %q", got, want)
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty on success", stderr.String())
		}
	})

	t.Run("printed", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		o := &opts.Options{Input: writeInput(t, sampleReport)}

		if err := run(o, nil, &stdout, &stderr); err != nil {
			t.Fatal(err)
		}
		if got, want := stdout.String(), sampleReport+"report successfully printed\n"; got != want {
			t.Fatalf("stdout = %q want %q", got, want)
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty on success", stderr.String())
		}
	})

	t.Run("written", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "out.txt")
		var stdout, stderr bytes.Buffer
		o := &opts.Options{Input: writeInput(t, sampleReport), Output: out}

		if err := run(o, nil, &stdout, &stderr); err != nil {
			t.Fatal(err)
		}
		if got, want := stdout.String(), "report successfully written\n"; got != want {
			t.Fatalf("stdout = %q want %q", got, want)
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty on success", stderr.String())
		}
		written, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if string(written) != sampleReport {
			t.Fatalf("file = %q", written)
		}
	})
}

// TestReleaseVersionsMatchGo runs the `make check-version` guard as part of `go test ./...`,
// so a spec or changelog that drifts from internal/version fails the suite.
func TestReleaseVersionsMatchGo(t *testing.T) {
	if bad := version.CheckRelease("."); len(bad) > 0 {
		t.Fatalf("version drift (internal/version.Version = %q):\n  %s",
			version.Version, strings.Join(bad, "\n  "))
	}
}

// TestRunSiteOverrideApplies makes sure --input plus --site works unmodified.
func TestRunSiteOverrideApplies(t *testing.T) {
	var stdout bytes.Buffer
	o := &opts.Options{Input: writeInput(t, sampleReport), Site: "newsite"}
	if err := run(o, nil, &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "site: newsite\n") {
		t.Fatalf("site not overridden: %q", stdout.String())
	}
}
