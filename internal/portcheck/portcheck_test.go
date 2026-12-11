package portcheck

import (
	"errors"
	"net"
	"strings"
	"testing"
)

func TestExplain(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	_, err = net.Listen("tcp4", l.Addr().String())
	if !InUse(err) {
		t.Fatalf("expected address in use, got %v", err)
	}
	msg := Explain(err, "tcp", port)
	if !strings.HasPrefix(msg, "TCP port ") || !strings.Contains(msg, "is used by") {
		t.Errorf("got %q", msg)
	}
	if got := Explain(errors.New("boom"), "udp", 67); got != "boom" {
		t.Errorf("got %q", got)
	}
}
