//go:build windows

package core

import (
	"fmt"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hide stops child processes from flashing a console window.
func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func isAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

func defaultBackend() string { return BackendADES }

func needAdmin(what string) error {
	if !isAdmin() {
		return fmt.Errorf("%s needs an elevated process: restart this program as Administrator", what)
	}
	return nil
}
