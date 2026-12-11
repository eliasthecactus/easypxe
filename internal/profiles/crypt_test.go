package profiles

import (
	"os/exec"
	"strings"
	"testing"
)

func TestSHA512CryptVector(t *testing.T) {
	// test vector from the SHA-crypt specification
	got := sha512Crypt("Hello world!", "saltstring")
	want := "$6$saltstring$svn8UoSVapNtMuq1ukKS4tPQd8iKwSMHWjl/O817G3uBnIFNjnQJuesI68u4OTLiBFdcbYEdFCoEOfaS35inz1"
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestSHA512CryptOpenSSL(t *testing.T) {
	for _, pw := range []string{"easypxe", "", strings.Repeat("long password ", 10)} {
		out, err := exec.Command("openssl", "passwd", "-6", "-salt", "o2opPVZWfwF8y/If", pw).Output()
		if err != nil {
			t.Skip("openssl not available")
		}
		want := strings.TrimSpace(string(out))
		if !strings.HasPrefix(want, "$6$") {
			continue // OpenSSL 3 prints "<NULL>" for an empty password
		}
		if got := sha512Crypt(pw, "o2opPVZWfwF8y/If"); got != want {
			t.Fatalf("%q: got %s want %s", pw, got, want)
		}
	}
}
