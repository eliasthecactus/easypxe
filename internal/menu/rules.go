package menu

import (
	"net"
	"regexp"
	"strings"

	"github.com/eliasthecactus/easypxe/internal/settings"
)

// Client is what iPXE reports about a PC when it loads the menu.
type Client struct {
	MAC          string // 52:54:00:12:34:56 (lowercase)
	IP           string
	Platform     string // pcbios, efi
	Arch         string // i386, x86_64, arm64
	UUID         string
	Serial       string
	Manufacturer string
	Product      string
	Asset        string
}

// Value returns the client's value for a rule field.
func (c Client) Value(field string) string {
	switch field {
	case settings.FieldMAC:
		return c.MAC
	case settings.FieldIP:
		return c.IP
	case settings.FieldFirmware:
		switch c.Platform {
		case "pcbios":
			return "bios"
		case "efi":
			return "uefi"
		}
	case settings.FieldArch:
		switch c.Arch {
		case "i386", "x86_64":
			return "x86"
		case "arm64":
			return "arm64"
		}
	case settings.FieldManufacturer:
		return c.Manufacturer
	case settings.FieldProduct:
		return c.Product
	case settings.FieldSerial:
		return c.Serial
	case settings.FieldUUID:
		return c.UUID
	case settings.FieldAsset:
		return c.Asset
	}
	return ""
}

// MatchRule returns the first enabled rule that matches c.
func MatchRule(rules []settings.BootRule, c Client) (settings.BootRule, bool) {
	for _, r := range rules {
		if r.Enabled && Matches(r, c) {
			return r, true
		}
	}
	return settings.BootRule{}, false
}

// Matches reports whether all conditions of r match c.
func Matches(r settings.BootRule, c Client) bool {
	for _, m := range r.Match {
		if !matchOne(m, c) {
			return false
		}
	}
	return true
}

func matchOne(m settings.RuleMatch, c Client) bool {
	have := strings.TrimSpace(c.Value(m.Field))
	if have == "" {
		return false
	}
	for _, want := range strings.Split(m.Value, ",") {
		want = strings.TrimSpace(want)
		switch m.Field {
		case settings.FieldIP:
			if f, ok := settings.ParseIPMatch(want); ok && f(net.ParseIP(have)) {
				return true
			}
		case settings.FieldMAC:
			want = strings.ToLower(strings.ReplaceAll(want, "-", ":"))
			if !strings.ContainsAny(want, "*?") && len(want) < 17 {
				want += "*" // a prefix like 00:1a:2b
			}
			if glob(want, strings.ToLower(have)) {
				return true
			}
		default:
			if glob(want, have) {
				return true
			}
		}
	}
	return false
}

// glob matches s against a pattern with * and ?, ignoring case.
func glob(pattern, s string) bool {
	var b strings.Builder
	b.WriteString("(?is)^")
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	return err == nil && re.MatchString(s)
}
