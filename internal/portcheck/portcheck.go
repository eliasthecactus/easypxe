// Package portcheck explains "address already in use" errors by naming the
// program that holds the port (Linux only, needs root to see other users).
package portcheck

import (
	"errors"
	"strings"
	"syscall"
)

// InUse reports whether err means the port is taken.
func InUse(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, syscall.EADDRINUSE) || strings.Contains(err.Error(), "address already in use")
}

// Explain returns a readable reason for a failed bind on proto ("tcp" or
// "udp") and port, naming the owner when it can be found.
func Explain(err error, proto string, port int) string {
	if !InUse(err) {
		return err.Error()
	}
	if o := Owner(proto, port); o != "" {
		return strings.ToUpper(proto) + " port " + itoa(port) + " is used by " + o
	}
	return strings.ToUpper(proto) + " port " + itoa(port) + " is used by another program"
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
