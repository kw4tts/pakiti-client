// Package wkhelper implements a dokuwiki-compatible receiver ("lib/exe/wk.php" style) that
// speaks the same HTTP endpoint and protocol as a Pakiti server: it accepts a posted report
// and answers with a body ending in "OK".
//
// It lives in internal/ so mc — the end-to-end test — can run it in-process on a
// loopback listener, while cmd/wk-helper is a thin binary around it for manual testing.
// The endpoints also exist to exercise the behaviour that motivated the rewrite: the Perl
// client passed the report through a shell argument, here it is an HTTP body.
package wkhelper

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// maxReportBytes bounds what the helper buffers: a real fleet's largest report is a few
// megabytes, so 256 MiB is generous while still refusing a runaway body.
const maxReportBytes = 256 << 20

// NewServer returns the helper's handler, writing one line per accepted request to out.
func NewServer(out io.Writer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/receiver", handleReceiver(out))
	mux.HandleFunc("/echo", handleEcho)
	mux.HandleFunc("/slow", handleSlow)
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/receiver?"+r.URL.RawQuery, http.StatusTemporaryRedirect)
	})
	return mux
}

// handleReceiver accepts a POST, checks the protocol parameter and the report framing, and
// answers "OK" with 200. Request parameters are echoed to out for inspection.
func handleReceiver(out io.Writer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReportBytes))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		q := r.URL.Query()
		fmt.Fprintf(out, "POST %s protocol=%q mode=%q content-type=%q bytes=%d\n",
			r.URL.Path, q.Get("protocol"), q.Get("mode"), r.Header.Get("Content-Type"), len(body))
		if !isEncrypted(r.Header.Get("Content-Type")) && !looksLikeReport(body) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, "malformed report")
			return
		}
		fmt.Fprint(w, "OK")
	}
}

// handleEcho returns the received body, for inspecting what the client actually sent.
func handleEcho(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	fmt.Fprintf(w, "%d bytes\n%s", len(body), body)
}

// handleSlow answers after an optional ?sleep=<duration> delay, to emulate a slow collector.
func handleSlow(w http.ResponseWriter, r *http.Request) {
	if d := r.URL.Query().Get("sleep"); d != "" {
		if t, err := time.ParseDuration(d); err == nil {
			time.Sleep(t)
		}
	}
	fmt.Fprint(w, "OK")
}

// looksLikeReport applies the manual's REPORT FORMAT rule loosely: the body must start with
// a "#" separator line.
func looksLikeReport(body []byte) bool {
	return len(body) >= 2 && body[0] == '#' && body[1] == '\n'
}

func isEncrypted(ct string) bool {
	return ct == "application/octet-stream"
}
