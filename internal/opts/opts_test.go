package opts_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/CESNET/pakiti-client/internal/opts"
)

func TestParseFlagForms(t *testing.T) {
	o, err := opts.ParseWith([]string{
		"--url=http://h/p", "--site", "s1", "--disable-tls-checks",
		"--rndsleep", "10", "--svmonreport",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.URL != "http://h/p" || o.Site != "s1" || !o.DisableTLSChecks || !o.SvmonReport {
		t.Fatalf("unexpected options: %+v", o)
	}
	if o.RandomSleep != 10 {
		t.Fatalf("rndsleep = %d", o.RandomSleep)
	}
}

func TestParseAbbreviation(t *testing.T) {
	// Getopt::Long accepts unique prefixes; --dis is unambiguous.
	o, err := opts.ParseWith([]string{"--dis"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.DisableTLSChecks {
		t.Fatal("--dis did not resolve to --disable-tls-checks")
	}
}

func TestParseCommandOptions(t *testing.T) {
	o, err := opts.ParseWith([]string{"--rpm", "/usr/local/bin/rpm", "--uname", "/bin/false"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.Commands["rpm"] != "/usr/local/bin/rpm" || o.Commands["uname"] != "/bin/false" {
		t.Fatalf("commands = %v", o.Commands)
	}
}

func TestParseUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--nosuchoption"},
		{"positional"},
		{"--site"}, // missing value
	} {
		_, err := opts.ParseWith(args, nil)
		if err == nil {
			t.Fatalf("%v: expected error", args)
		}
		if opts.ExitStatusFor(err) != 2 {
			t.Fatalf("%v: exit status %d", args, opts.ExitStatusFor(err))
		}
	}
}

func TestParseHelpAndManual(t *testing.T) {
	for flag, want := range map[string]opts.Action{"--help": opts.ActionHelp, "-h": opts.ActionHelp, "--manual": opts.ActionManual} {
		o, err := opts.ParseWith([]string{flag}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if o.Action != want {
			t.Fatalf("%s: action %v want %v", flag, o.Action, want)
		}
	}
}

func TestConfigLayer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pakiti-client.cfg")
	cfg := `#
# comment
url = http://from-config/p
site = cfgsite
encrypt = <<EOT
-----BEGIN CERTIFICATE-----
MIIB
-----END CERTIFICATE-----
EOT
`
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	// The command line wins over the file.
	o, err := opts.ParseWith([]string{"--config", path, "--url", "http://from-cli/p"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.URL != "http://from-cli/p" {
		t.Fatalf("url = %q", o.URL)
	}
	if o.Site != "cfgsite" {
		t.Fatalf("site = %q", o.Site)
	}
	if want := "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"; o.Encrypt != want {
		t.Fatalf("encrypt = %q", o.Encrypt)
	}
}

func TestConfigMissingHeredocTag(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.cfg")
	if err := os.WriteFile(path, []byte("encrypt = <<EOT\nabc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := opts.ParseWith([]string{"--config", path}, nil)
	if err == nil {
		t.Fatal("expected error for unterminated heredoc")
	}
	var ue *opts.UsageError
	if !errors.As(err, &ue) || ue.Code != 1 {
		t.Fatalf("unexpected error type: %v", err)
	}
}

func TestLookPathIn(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "faketool")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := opts.LookPathIn([]string{dir}, "faketool"); got != exe {
		t.Fatalf("got %q want %q", got, exe)
	}
	if got := opts.LookPathIn([]string{dir}, "missing"); got != "" {
		t.Fatalf("got %q for missing command", got)
	}
}
