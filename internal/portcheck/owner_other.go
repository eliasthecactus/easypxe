//go:build !linux

package portcheck

// Owner is only implemented on Linux.
func Owner(proto string, port int) string { return "" }
