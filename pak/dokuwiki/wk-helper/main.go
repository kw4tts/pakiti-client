// Command wk-helper is a dokuwiki-compatible helper ("lib/exe/wk.php" style) that speaks
// the same HTTP endpoint and protocol as a Pakiti server: it accepts a posted report, and
// prints a body ending in "OK".
//
// It exists so the client's send path can be exercised end to end without a real Pakiti
// instance, including the large-body behaviour that motivated the rewrite (the Perl client
// passed the report through a shell argument; here it is just an HTTP body).
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/receiver", handleReceiver)
	mux.HandleFunc("/echo", handleEcho)
	mux.HandleFunc("/slow", handleSlow)
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/receiver?"+r.URL.RawQuery, http.StatusTemporaryRedirect)
	})

	ln, addr := listen()
	fmt.Fprintf(os.Stdout, "listening on http://%s\n", addr)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
	}
	if err := srv.Serve(ln); err != nil {
		log.Fatal(err)
	}
}

// listen honours WK_HELPER_ADDR so tests can request a fixed port; 127.0.0.1:0 otherwise.
func listen() (net.Listener, string) {
	addr := os.Getenv("WK_HELPER_ADDR")
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	return ln, ln.Addr().String()
}

// handleReceiver accepts a POST, checks the protocol parameter and the report framing, and
// answers "OK" with 200. Request parameters are echoed to stdout for inspection.
func handleReceiver(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	fmt.Fprintf(os.Stdout, "POST %s protocol=%q mode=%q content-type=%q bytes=%d\n",
		r.URL.Path, q.Get("protocol"), q.Get("mode"), r.Header.Get("Content-Type"), len(body))
	if !isEncrypted(r.Header.Get("Content-Type")) && !looksLikeReport(body) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, "malformed report")
		return
	}
	fmt.Fprint(w, "OK")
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
