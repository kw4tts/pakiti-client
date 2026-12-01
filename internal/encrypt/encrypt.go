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
package encrypt

import (
	"bytes"
	"fmt"
	"os"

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

// IsPath reports whether the --encrypt value names a file rather than inline PEM.
func (e Encrypter) IsPath() (bool, error) {
	if bytes.ContainsRune([]byte(e.Certificate), '\n') {
		return false, nil
	}
	fi, err := os.Stat(e.Certificate)
	if err != nil {
		return false, fmt.Errorf("pakiti-client: invalid certificate: %s", e.Certificate)
	}
	if fi.IsDir() {
		return false, fmt.Errorf("pakiti-client: invalid certificate: %s", e.Certificate)
	}
	return true, nil
}

// Encrypt returns the certificate blob.
//
// Status: SCAFFOLD. The command shape (stdin/stdout instead of temp files) is settled;
// wire it up together with the temp-file handling for inline certificates.
func (e Encrypter) Encrypt(report []byte) ([]byte, error) {
	if e.OpenSSL == "" {
		return nil, fmt.Errorf("pakiti-client: option --encrypt requires openssl")
	}
	_ = report
	return nil, fmt.Errorf("pakiti-client: S/MIME encryption not implemented yet")
}

// run is kept small and explicit so the argv is reviewable: no shell, no string building.
func (e Encrypter) run(certPath string, report []byte) ([]byte, error) {
	res, err := execx.Run(execx.Command{
		Path:  e.OpenSSL,
		Args:  []string{"smime", "-encrypt", "-binary", "-aes-256-cbc", "-outform", "DER", certPath},
		Stdin: report,
	})
	if err != nil {
		return nil, err
	}
	return res.Stdout, nil
}
