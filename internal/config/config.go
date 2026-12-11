// Package config reads the few settings that live in the environment.
// Everything else is configured in the web UI and stored in the data dir.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AdminUser     string
	AdminPassword string
	UIPort        int
	BootPort      int
	TFTPPort      int
	DataDir       string
	Interface     string // initial interface, "" = auto
	ServerIP      string // initial advertised IP, "" = from interface
	TLS           bool
	TLSCert       string
	TLSKey        string
	UpdateCheck   bool // ask GitHub once a day for a newer release
}

// MinPasswordLength is enforced on EASYPXE_ADMIN_PASSWORD.
const MinPasswordLength = 8

func Load() (*Config, error) {
	c := &Config{
		AdminUser: env("EASYPXE_ADMIN_USER", "admin"),
		DataDir:   env("EASYPXE_DATA_DIR", "/data"),
		Interface: os.Getenv("EASYPXE_INTERFACE"),
		ServerIP:  os.Getenv("EASYPXE_SERVER_IP"),
		TLSCert:   os.Getenv("EASYPXE_TLS_CERT"),
		TLSKey:    os.Getenv("EASYPXE_TLS_KEY"),
	}
	var err error
	if c.AdminPassword, err = secret("EASYPXE_ADMIN_PASSWORD"); err != nil {
		return nil, err
	}
	if c.AdminPassword == "" {
		return nil, errors.New("EASYPXE_ADMIN_PASSWORD (or EASYPXE_ADMIN_PASSWORD_FILE) must be set")
	}
	if len(c.AdminPassword) < MinPasswordLength {
		return nil, fmt.Errorf("EASYPXE_ADMIN_PASSWORD must be at least %d characters", MinPasswordLength)
	}
	if c.UIPort, err = port("EASYPXE_UI_PORT", 8443); err != nil {
		return nil, err
	}
	if c.BootPort, err = port("EASYPXE_BOOT_PORT", 8080); err != nil {
		return nil, err
	}
	if c.TFTPPort, err = port("EASYPXE_TFTP_PORT", 69); err != nil {
		return nil, err
	}
	if c.UIPort == c.BootPort {
		return nil, errors.New("EASYPXE_UI_PORT and EASYPXE_BOOT_PORT must differ")
	}
	switch strings.ToLower(env("EASYPXE_TLS", "on")) {
	case "on", "true", "1", "yes":
		c.TLS = true
	case "off", "false", "0", "no":
		c.TLS = false
	default:
		return nil, errors.New("EASYPXE_TLS must be on or off")
	}
	switch strings.ToLower(env("EASYPXE_UPDATE_CHECK", "on")) {
	case "on", "true", "1", "yes":
		c.UpdateCheck = true
	case "off", "false", "0", "no":
		c.UpdateCheck = false
	default:
		return nil, errors.New("EASYPXE_UPDATE_CHECK must be on or off")
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return nil, errors.New("set both EASYPXE_TLS_CERT and EASYPXE_TLS_KEY, or neither")
	}
	return c, nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// secret reads KEY, or the file named by KEY_FILE (Docker secrets).
func secret(key string) (string, error) {
	if f := os.Getenv(key + "_FILE"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return "", fmt.Errorf("%s_FILE: %w", key, err)
		}
		return strings.TrimRight(string(b), "\r\n"), nil
	}
	return os.Getenv(key), nil
}

func port(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	p, err := strconv.Atoi(v)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("%s: invalid port %q", key, v)
	}
	return p, nil
}
