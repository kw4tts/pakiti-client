package send_test

import (
	"net"
	"time"
)

// probeLoopback reports whether a loopback listener can be created, so tests can skip
// instead of panicking when the environment forbids it.
func probeLoopback() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}
