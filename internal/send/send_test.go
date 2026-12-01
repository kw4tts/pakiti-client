package send_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/CESNET/pakiti-client/internal/send"
)

func TestBuildURL(t *testing.T) {
	cases := []struct {
		url   string
		mode  string
		noVer bool
		want  string
	}{
		{"http://h/p", "", false, "http://h/p?protocol=5"},
		{"http://h/p", "store-only", false, "http://h/p?mode=store-only&protocol=5"},
		{"http://h/p", "a b", false, "http://h/p?mode=a+b&protocol=5"},
		{"http://h/p?x=1", "", false, "http://h/p?protocol=5&x=1"},
		{"http://h/p", "m", true, "http://h/p?mode=m"},
	}
	for _, c := range cases {
		got, err := send.BuildURL(c.url, c.mode, c.noVer)
		if err != nil {
			t.Fatalf("%s: %v", c.url, err)
		}
		if got != c.want {
			t.Errorf("BuildURL(%q,%q,%v) = %q want %q", c.url, c.mode, c.noVer, got, c.want)
		}
	}
}

// roundTripFunc lets tests replace the transport, so no listener or network is needed.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendAcceptsAny2xx(t *testing.T) {
	var gotBody, gotCT, gotURL string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		gotCT = r.Header.Get("Content-Type")
		gotURL = r.URL.String()
		// Deliberately no "OK" suffix: the Perl curl path would have failed here.
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       io.NopCloser(strings.NewReader("report accepted")),
			Header:     make(http.Header),
		}, nil
	})}

	body, err := send.Send(send.Options{
		URL:    "http://h/receiver",
		Report: []byte("#\nsite: x\n#\n"),
		Mode:   "store-only",
		Client: client,
	})
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}
	if string(body) != "report accepted" {
		t.Fatalf("body = %q", body)
	}
	if gotBody != "#\nsite: x\n#\n" {
		t.Fatalf("server got %q", gotBody)
	}
	if gotCT != "text/plain; charset=utf-8" {
		t.Fatalf("content-type = %q", gotCT)
	}
	if gotURL != "http://h/receiver?mode=store-only&protocol=5" {
		t.Fatalf("url = %q", gotURL)
	}
}

func TestSendNon2xxIsError(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Status:     "400 Bad Request",
			Body:       io.NopCloser(strings.NewReader("malformed report")),
			Header:     make(http.Header),
		}, nil
	})}

	_, err := send.Send(send.Options{URL: "http://h/p", Report: []byte("x"), Client: client})
	if err == nil {
		t.Fatal("expected error for 400")
	}
	if !strings.Contains(err.Error(), "malformed report") {
		t.Fatalf("error does not relay server body: %v", err)
	}
}

func TestSendTransportError(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})}
	_, err := send.Send(send.Options{URL: "http://h/p", Report: []byte("x"), Client: client})
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("err = %v", err)
	}
}

// TestLoopbackGuard documents why the suite avoids httptest.NewServer: it binds a loopback
// listener, which some sandboxes forbid.
func TestLoopbackGuard(t *testing.T) {
	if err := probeLoopback(); err != nil {
		t.Skipf("loopback listeners unavailable in this environment: %v", err)
	}
}
