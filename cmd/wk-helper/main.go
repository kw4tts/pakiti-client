// Command wk-helper runs the dokuwiki-compatible receiver from internal/wkhelper for manual
// testing: it accepts a posted report and prints "OK", the way a Pakiti server does.
//
//	go run ./cmd/wk-helper            # listens on 127.0.0.1:<random port>
//	WK_HELPER_ADDR=127.0.0.1:8080 go run ./cmd/wk-helper
//
// The automated end-to-end test (e2e_test.go) uses internal/wkhelper in-process instead.
package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/CESNET/pakiti-client/internal/wkhelper"
)

func main() {
	addr := os.Getenv("WK_HELPER_ADDR")
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stdout, "listening on http://%s\n", ln.Addr().String())
	srv := &http.Server{
		Handler:           wkhelper.NewServer(os.Stdout),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
	}
	log.Fatal(srv.Serve(ln))
}
