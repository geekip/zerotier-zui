package server

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const defaultZeroTierPath = "/usr/sbin/zerotier-one"
const defaultZeroTierHome = "/var/lib/zerotier-one"

func detectZeroTier(dir string) daemonConfig {
	c := daemonConfig{ZtPath: defaultZeroTierPath, ZtHome: defaultZeroTierHome}
	for _, path := range []string{filepath.Join(dir, "zerotier-one"), "/usr/bin/zerotier-one"} {
		if executableFile(path) {
			c.ZtPath = path
			break
		}
	}
	if home := filepath.Join(dir, "one-data"); usableZeroTierHome(home) {
		c.ZtHome = home
	}
	return c
}

func executableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	_, err = exec.LookPath(path)
	return err == nil
}

// A portable home can contain an existing node identity or the configuration for
// its first start. A port, PID or public identity alone cannot identify that node.
func usableZeroTierHome(home string) bool {
	path := filepath.Join(home, "identity.secret")
	info, err := os.Stat(path)
	hasIdentity := err == nil
	if hasIdentity {
		// The node reads the identity into a 2048-byte buffer.
		if !info.Mode().IsRegular() || info.Size() >= 2048 {
			return false
		}
		b, err := os.ReadFile(path)
		if err != nil || !validPrivateIdentity(strings.TrimSpace(string(b))) {
			return false
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false
	} else if _, err := os.Stat(filepath.Join(home, "identity.public")); !errors.Is(err, os.ErrNotExist) {
		// Starting with only the public identity would silently generate a different node.
		return false
	}
	// readLocalConf also handles the optional file when it is absent. Skip
	// non-regular candidates before reading, particularly FIFOs during startup.
	if info, err := os.Stat(filepath.Join(home, "local.conf")); err == nil && !info.Mode().IsRegular() {
		return false
	}
	local, err := readLocalConf(home)
	if err != nil {
		return false
	}
	_, planet, err := readPlanet(home)
	return err == nil && (hasIdentity || local.original != nil || planet != nil)
}
