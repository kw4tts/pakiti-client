package send

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestDefaultClientDisablesTLSChecks pins --disable-tls-checks to "skip verification and
// nothing else": the transport is still TLS, the timeout is finite, and a redirect hook is
// installed.
func TestDefaultClientDisablesTLSChecks(t *testing.T) {
	plain := DefaultClient(false)
	insecure := DefaultClient(true)

	tr, ok := insecure.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", insecure.Transport)
	}
	if tr.TLSClientConfig == nil || !tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify not set with --disable-tls-checks")
	}
	if ptr, ok := plain.Transport.(*http.Transport); ok && ptr.TLSClientConfig != nil && ptr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("verification disabled without --disable-tls-checks")
	}
	if insecure.CheckRedirect == nil || insecure.Timeout == 0 {
		t.Fatal("redirect hook or timeout missing")
	}
}

// TestRedirectKeepsPOST drives the redirect hook directly: by the time CheckRedirect sees a
// 302 retarget, Go has turned it into a GET with no body, and keepPost must restore both.
func TestRedirectKeepsPOST(t *testing.T) {
	prev, err := http.NewRequest(http.MethodPost, "http://h/a", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	if prev.GetBody == nil {
		t.Fatal("GetBody not set by NewRequest")
	}
	next, err := http.NewRequest(http.MethodGet, "http://h/b", nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := keepPost(next, []*http.Request{prev}); err != nil {
		t.Fatal(err)
	}
	if next.Method != http.MethodPost {
		t.Fatalf("method = %s, want POST", next.Method)
	}
	body, _ := io.ReadAll(next.Body)
	if string(body) != "payload" {
		t.Fatalf("body = %q, want payload", body)
	}
}

// TestRedirectLimit stops after ten hops instead of looping forever.
func TestRedirectLimit(t *testing.T) {
	next, err := http.NewRequest(http.MethodGet, "http://h/z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := keepPost(next, make([]*http.Request, 10)); err == nil {
		t.Fatal("expected an error after 10 redirects")
	}
}
