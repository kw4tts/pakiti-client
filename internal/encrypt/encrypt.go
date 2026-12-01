// Package encrypt wraps the S/MIME encryption of a report.
//
// The legacy code writes the report and the certificate to a temporary directory and runs
// (src/perl/pakiti-client:347-368):
//
//	openssl smime -encrypt -binary -aes-256-cbc -outform DER -in <tmp>/in \
//	    -out <tmp>/out <cert-path>
//
// with RANDFILE pointed at the temp directory. We keep the subprocess (no new dependency,
// and openssl's output must be byte-compatible with what the server expects) but remove
// the temporary files: the report goes in on stdin and the DER blob comes back on stdout.
//
//	stdin: report            stdout: DER
//	openssl smime -encrypt -binary -aes-256-cbc -outform DER <cert-path>
//
// The certificate argument is the value of --encrypt; when it contains a newline it is an
// inline PEM, which we materialise in a private temp dir owned by this process (mode
// 0700, removed on exit) because openssl needs a file for the recipient certificate.
//
// RANDFILE is exported only for the inline case, pointing inside that temp dir. OpenSSL 1.x
// writes and reads a seed file there; doing the same keeps a cron job from creating
// $HOME/.rnd, which is what the Perl client guarded against. OpenSSL 3 ignores it, so the
// variable is harmless on current hosts.
package encrypt

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/CESNET/pakiti-client/internal/execx"
)

// Encrypter produces a DER blob from a report.
type Encrypter struct {
	// OpenSSL is the resolved path of the openssl command; required.
	OpenSSL string
	// Certificate is either a path to a PEM file or the PEM content itself.
	Certificate string
	// TempDir is where an inline certificate is materialised. Empty means os.TempDir().
	TempDir string
}

// IsPath reports whether the --encrypt value names an existing regular file rather than
// inline PEM. The order of the checks is the legacy one (src/perl/pakiti-client:355-362):
// a newline in the value makes it inline, otherwise it must be an existing regular file.
func (e Encrypter) IsPath() (bool, error) {
	if bytes.ContainsRune([]byte(e.Certificate), '\n') {
		return false, nil
	}
	fi, err := os.Stat(e.Certificate)
	if err != nil || fi.IsDir() {
		return false, fmt.Errorf("pakiti-client: invalid certificate: %s", e.Certificate)
	}
	return true, nil
}

// Encrypt returns the DER blob for report.
func (e Encrypter) Encrypt(report []byte) ([]byte, error) {
	if e.OpenSSL == "" {
		return nil, fmt.Errorf("pakiti-client: option --encrypt requires openssl")
	}
	isPath, err := e.IsPath()
	if err != nil {
		return nil, err
	}
	if isPath {
		return e.run(e.Certificate, report, nil)
	}

	dir, err := os.MkdirTemp(e.TempDir, "pakiti-client-")
	if err != nil {
		return nil, fmt.Errorf("pakiti-client: cannot create temporary directory: %w", err)
	}
	defer os.RemoveAll(dir)

	certPath := filepath.Join(dir, "cert")
	if err := os.WriteFile(certPath, []byte(e.Certificate), 0o600); err != nil {
		return nil, fmt.Errorf("pakiti-client: cannot create %s: %w", certPath, err)
	}
	return e.run(certPath, report, []string{"RANDFILE=" + filepath.Join(dir, "rnd")})
}

// run is kept small and explicit so the argv is reviewable: no shell, no string building.
func (e Encrypter) run(certPath string, report []byte, env []string) ([]byte, error) {
	res, err := execx.Run(execx.Command{
		Path:  e.OpenSSL,
		Args:  []string{"smime", "-encrypt", "-binary", "-aes-256-cbc", "-outform", "DER", certPath},
		Stdin: report,
		Env:   env,
	})
	if err != nil {
		return nil, err
	}
	if len(res.Stdout) == 0 {
		return nil, fmt.Errorf("pakiti-client: %s returned nothing", e.OpenSSL)
	}
	return res.Stdout, nil
}
