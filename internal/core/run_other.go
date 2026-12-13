//go:build !windows && !linux

package core

import (
	"fmt"
	"os"
	"os/exec"
)

func hide(*exec.Cmd) {}

func isAdmin() bool { return os.Geteuid() == 0 }

func defaultBackend() string { return BackendADES }

func needAdmin(what string) error {
	if !isAdmin() {
		return fmt.Errorf("%s needs root privileges: run with sudo", what)
	}
	return nil
}

func applyOSPower(profile) error { return nil }

func ultimateActive() bool { return false }
