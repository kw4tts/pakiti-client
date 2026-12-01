package main

import (
	"bytes"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CESNET/pakiti-client/internal/version"
	wkhelper "github.com/CESNET/pakiti-client/internal/wkhelper"
)

// roomy makes a missing loopback listener a failure instead of a skip. `make e2e-roomy`
// passes -roomy-e2e so the CI job that is supposed to exercise the HTTP path cannot pass by
// skipping it, the way a restrictive sandbox would.
var roomy = flag.Bool("roomy-e2e", false, "fail (rather than skip) when loopback networking is unavailable")

// abs returns rel as an absolute path, so fixture commands are passed to the client as
// --rpm/--uname and never resolved against the host's $PATH.
func abs(t *testing.T, rel string) string {
	t.Helper()
	p, err := filepath.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// fixtures is the directory of fake package-management commands.
func fixtures(t *testing.T) string { return abs(t, "testdata/bin") }

// collectArgs points the client at the fixture commands and a fixed identity, so the report
// does not depend on the host's package database, host name or /etc/*-release.
func collectArgs(t *testing.T) []string {
	fix := fixtures(t)
	return []string{
		"--rpm", filepath.Join(fix, "rpm"),
		"--uname", filepath.Join(fix, "uname"),
		"--hostname", filepath.Join(fix, "hostname"),
		"--lsb_release", filepath.Join(fix, "lsb_release"),
		"--host", "e2e.example.com",
		"--site", "e2e",
		"--tag", "canary",
	}
}

// buildBinary compiles the real client into the test's temp dir.
func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pakiti-client")
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", bin, ".")
	// Inherit the suite's caches explicitly: a standalone `./e2e.test` binary would
	// otherwise fall back to $HOME, which sandboxes that block $HOME do not allow.
	env := append(os.Environ(), "CGO_ENABLED=0")
	if dir := os.Getenv("GOCACHE"); dir != "" {
		env = append(env, "HOME="+filepath.Dir(dir))
	}
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// requireLoopback skips (or, under -roomy-e2e, fails) when no loopback listener can be bound.
func requireLoopback(t *testing.T) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		ln.Close()
		return
	}
	if *roomy {
		t.Fatalf("loopback networking unavailable: %v", err)
	}
	t.Skipf("loopback listeners unavailable in this sandbox: %v (run `make e2e-roomy` on a normal host)", err)
}

// syncBuffer is a goroutine-safe sink for the helper's request log.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startHelper runs wk-helper in-process on a loopback listener.
func startHelper(t *testing.T) (baseURL string, log *syncBuffer) {
	t.Helper()
	requireLoopback(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	log = &syncBuffer{}
	srv := &http.Server{Handler: wkhelper.NewServer(log), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return "http://" + ln.Addr().String(), log
}

// execCmd executes cmd and returns its two streams separately.
func execCmd(t *testing.T, cmd *exec.Cmd) (stdout, stderr string, err error) {
	t.Helper()
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	return out.String(), errb.String(), err
}

// TestEndToEndCollectPrint needs no network: the real binary collects from the fixture
// commands, formats a report and writes it to a file. With --encrypt the report becomes a
// DER blob that the real openssl decrypts back to exactly what was written, which is the
// staging-on-disk path a host uses when the server is unreachable.
func TestEndToEndCollectPrint(t *testing.T) {
	bin := buildBinary(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "report.txt")

	cmd := exec.Command(bin, append(collectArgs(t), "--output", out)...)
	stdout, stderr, err := execCmd(t, cmd)
	if err != nil {
		t.Fatalf("%v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if want := "report successfully written\n"; stdout != want {
		t.Fatalf("stdout = %q want %q", stdout, want)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty on success", stderr)
	}

	report, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	// The header is sorted (arch, host, kernel, packager, site, system, tag, version), one
	// "key: value" per line between the two separators. The package block is compared with
	// the Perl golden in internal/collect; here only the framing, the header fields and one
	// known package line are pinned.
	// The report is "#\nheader\n#\npackages\n#\n", so splitting on "#\n" yields four
	// pieces: ["", header, packages, ""]. The Perl client joins header lines with "\n" and
	// writes packages verbatim, hence the trailing newline before the final separator.
	blocks := strings.Split(string(report), "#\n")
	if len(blocks) != 4 || blocks[0] != "" || blocks[3] != "" {
		t.Fatalf("report is not #-header-#-packages-#, got %d blocks:\n%s", len(blocks), report)
	}
	header := strings.Split(strings.TrimSuffix(blocks[1], "\n"), "\n")
	for i := 0; i < len(header)-1; i++ {
		if header[i] >= header[i+1] {
			t.Fatalf("header not sorted at %q: \n%s", header[i], blocks[1])
		}
	}
	for _, want := range []string{
		"site: e2e", "tag: canary", "host: e2e.example.com", "version: 1", "packager: rpm",
	} {
		if !strings.Contains("\n"+blocks[1], "\n"+want+"\n") {
			t.Fatalf("header missing %q:\n%s", want, blocks[1])
		}
	}
	if !strings.Contains(blocks[2], "bash\t0:5.1.8-6.el9\tx86_64\n") {
		t.Fatalf("package block missing bash:\n%s", blocks[2])
	}

	openssl, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("openssl not installed; encryption round-trip not exercised")
	}
	key, cert := makeCert(t, openssl, dir)
	enc := filepath.Join(dir, "report.der")
	cmd = exec.Command(bin, append(collectArgs(t),
		"--encrypt", cert, "--openssl", openssl, "--output", enc)...)
	if _, stderr, err := execCmd(t, cmd); err != nil {
		t.Fatalf("encrypt: %v\n%s", err, stderr)
	}
	dec := exec.Command(openssl, "smime", "-decrypt", "-inform", "DER",
		"-in", enc, "-inkey", key, "-certfile", cert)
	plain, err := dec.Output()
	if err != nil {
		t.Fatalf("openssl decrypt: %v", err)
	}
	if !bytes.Equal(plain, report) {
		t.Fatalf("decrypted report differs from the printed one")
	}
}

// TestEndToEndSend is the network half: the real binary posts to wk-helper over real HTTP
// and prints the server's answer followed by the status line, on stdout.
func TestEndToEndSend(t *testing.T) {
	bin := buildBinary(t)

	t.Run("collected", func(t *testing.T) {
		base, log := startHelper(t)
		cmd := exec.Command(bin, append(collectArgs(t),
			"--url", base+"/receiver", "--mode", "store-only")...)
		stdout, stderr, err := execCmd(t, cmd)
		if err != nil {
			t.Fatalf("%v\nstdout: %s\nstderr: %s", err, stdout, stderr)
		}
		if want := "OK\nreport successfully sent\n"; stdout != want {
			t.Fatalf("stdout = %q want %q", stdout, want)
		}
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		want := fmt.Sprintf("POST /receiver protocol=%q mode=%q content-type=%q",
			version.ProtocolVersion, "store-only", "text/plain; charset=utf-8")
		if got := log.String(); !strings.Contains(got, want) {
			t.Fatalf("server log = %q, want %q", got, want)
		}
	})

	t.Run("survives-redirect", func(t *testing.T) {
		base, log := startHelper(t)
		cmd := exec.Command(bin, "--input", "-", "--url", base+"/redirect")
		cmd.Stdin = strings.NewReader(sampleReport)
		stdout, stderr, err := execCmd(t, cmd)
		if err != nil || stdout != "OK\nreport successfully sent\n" {
			t.Fatalf("err=%v stdout=%q stderr=%q", err, stdout, stderr)
		}
		// The 307 must have re-issued a POST with the body intact.
		if got := log.String(); !strings.Contains(got, "POST /receiver") {
			t.Fatalf("redirected POST not received: %q", got)
		}
	})

	t.Run("multi-megabyte-body", func(t *testing.T) {
		base, log := startHelper(t)
		big := largeReport(8 << 20)
		cmd := exec.Command(bin, "--input", "-", "--url", base+"/echo")
		cmd.Stdin = strings.NewReader(big)
		stdout, stderr, err := execCmd(t, cmd)
		if err != nil {
			t.Fatalf("%v\nstderr: %s", err, stderr)
		}
		// /echo answers "<n> bytes\n<body>"; the client appends the status line.
		want := fmt.Sprintf("%d bytes\n%s\nreport successfully sent\n", len(big), big)
		if stdout != want {
			t.Fatalf("server did not receive the full %d-byte body (got %d bytes back) [%s]",
				len(big), len(stdout), strings.TrimSpace(log.String()))
		}
	})

	t.Run("server-refusal-is-an-error", func(t *testing.T) {
		base, _ := startHelper(t)
		// A body that is not a report makes the helper answer 400 with an explanation.
		cmd := exec.Command(bin, "--input", "-", "--url", base+"/receiver")
		cmd.Stdin = strings.NewReader("not a report\n")
		stdout, stderr, err := execCmd(t, cmd)
		if err == nil {
			t.Fatalf("expected a non-zero exit, got stdout %q", stdout)
		}
		if !strings.Contains(stdout, "malformed report") || !strings.Contains(stderr, "400") {
			t.Fatalf("stdout = %q stderr = %q", stdout, stderr)
		}
	})
}

// largeReport builds a syntactically valid report of at least n bytes.
func largeReport(n int) string {
	var b strings.Builder
	b.WriteString("#\nsite: big\nhost: h\nversion: 1\n#\n")
	line := "package-name-0123456789\t0:1.2.3-4.el9\tx86_64\n"
	for b.Len() < n {
		b.WriteString(line)
	}
	b.WriteString("#\n")
	return b.String()
}

// makeCert creates a throwaway key and self-signed certificate with the host's openssl, so
// the S/MIME round-trip uses the real tool rather than a fixture.
func makeCert(t *testing.T, openssl, dir string) (key, cert string) {
	t.Helper()
	key, cert = filepath.Join(dir, "key.pem"), filepath.Join(dir, "cert.pem")
	gen := exec.Command(openssl, "req", "-x509", "-newkey", "rsa:2048", "-nodes",
		"-keyout", key, "-out", cert, "-days", "1", "-subj", "/CN=pakiti-e2e")
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("openssl req: %v\n%s", err, out)
	}
	return key, cert
}
