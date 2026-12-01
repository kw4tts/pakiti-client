package encrypt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeOpenSSL writes a shell script that records its argv and stdin, so the tests do not
// need a real OpenSSL installation. It is skipped where /bin/sh is unavailable.
func fakeOpenSSL(t *testing.T) (path, argvFile, stdinFile string) {
	t.Helper()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
	dir := t.TempDir()
	path = filepath.Join(dir, "openssl")
	argvFile = filepath.Join(dir, "argv")
	stdinFile = filepath.Join(dir, "stdin")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > " + argvFile + "\n" +
		"cat > " + stdinFile + "\n" +
		"printf 'DER'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, argvFile, stdinFile
}

const pem = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"

func TestEncryptInlineCertificate(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no shell")
	}
	openssl, argvFile, stdinFile := fakeOpenSSL(t)
	tmp := t.TempDir()

	out, err := Encrypter{OpenSSL: openssl, Certificate: pem, TempDir: tmp}.Encrypt([]byte("report body"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "DER" {
		t.Fatalf("stdout = %q", out)
	}
	stdin, _ := os.ReadFile(stdinFile)
	if string(stdin) != "report body" {
		t.Fatalf("report not piped on stdin: %q", stdin)
	}
	// The inline PEM must have been materialised in the temp dir, never in $HOME.
	argv, _ := os.ReadFile(argvFile)
	lines := strings.Split(strings.TrimSpace(string(argv)), "\n")
	certPath := lines[len(lines)-1]
	if !strings.HasPrefix(certPath, tmp) {
		t.Fatalf("certificate path %q is not under %q", certPath, tmp)
	}
	if _, err := os.Stat(certPath); err == nil {
		t.Fatal("certificate file should have been removed")
	}
}

func TestEncryptCertificateFile(t *testing.T) {
	openssl, argvFile, _ := fakeOpenSSL(t)
	cert := filepath.Join(t.TempDir(), "cert.pem")
	if err := os.WriteFile(cert, []byte(pem), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := (Encrypter{OpenSSL: openssl, Certificate: cert}).Encrypt([]byte("x")); err != nil {
		t.Fatal(err)
	}
	argv, _ := os.ReadFile(argvFile)
	if !strings.Contains(string(argv), cert) {
		t.Fatalf("argv does not use the certificate path: %q", argv)
	}
}

func TestEncryptWithoutOpenSSL(t *testing.T) {
	_, err := Encrypter{Certificate: pem}.Encrypt([]byte("x"))
	if err == nil || !strings.Contains(err.Error(), "requires openssl") {
		t.Fatalf("err = %v", err)
	}
}

func TestIsPath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(file, []byte(pem), 0o600); err != nil {
		t.Fatal(err)
	}

	if ok, err := (Encrypter{Certificate: file}).IsPath(); err != nil || !ok {
		t.Fatalf("file: ok=%v err=%v", ok, err)
	}
	if ok, err := (Encrypter{Certificate: pem}).IsPath(); err != nil || ok {
		t.Fatalf("inline: ok=%v err=%v", ok, err)
	}
	if _, err := (Encrypter{Certificate: filepath.Join(dir, "missing")}).IsPath(); err == nil {
		t.Fatal("missing file: expected error")
	}
	if _, err := (Encrypter{Certificate: dir}).IsPath(); err == nil {
		t.Fatal("directory: expected error")
	}
}
