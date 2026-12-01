package execx_test

import (
	"strings"
	"testing"

	"github.com/CESNET/pakiti-client/internal/execx"
)

func TestStrip(t *testing.T) {
	cases := map[string]string{
		"  hello   world  ":         "hello world",
		"a\tb\nc":                   "a b c",
		"weird\x00\x01chars":        "weirdchars",
		"non-ascii \u00e9\u00e8 ok": "non-ascii ok",
		"":                          "",
		"   ":                       "",
	}
	for in, want := range cases {
		if got := execx.Strip(in); got != want {
			t.Errorf("Strip(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunRejectsBareName(t *testing.T) {
	// A bare command name would be resolved through $PATH; refuse it.
	if _, err := execx.Run(execx.Command{Path: "echo", Args: []string{"x"}}); err == nil {
		t.Fatal("expected refusal for bare command name")
	}
}

func TestRunCapturesStderr(t *testing.T) {
	_, err := execx.Run(execx.Command{Path: "/bin/sh", Args: []string{"-c", "echo boom >&2; exit 3"}})
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error does not carry stderr: %v", err)
	}
	if !strings.Contains(err.Error(), "exit 3") {
		t.Fatalf("error does not carry exit status: %v", err)
	}
}

func TestRunStdin(t *testing.T) {
	res, err := execx.Run(execx.Command{Path: "/bin/cat", Stdin: []byte("payload")})
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Stdout) != "payload" {
		t.Fatalf("stdout = %q", res.Stdout)
	}
}

func TestCheck1EmptyIsError(t *testing.T) {
	_, err := execx.Check1(execx.Command{Path: "/bin/true"})
	if err == nil {
		t.Fatal("expected error for empty output")
	}
}
