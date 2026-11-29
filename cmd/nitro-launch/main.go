//go:build windows

// nitro-launch takes the place of C:\Program Files\NitroSense\Prerequisites\NitroSenseLauncher.exe.
// AcerHardwareService runs that path (as the logged-in user) whenever the NitroSense key is pressed,
// so installing this there points the key at new-nitrosense. See scripts/install.ps1.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// InstallDir is fixed rather than env-based: the hardware service may not hand us a full user environment.
const InstallDir = `C:\Program Files\new-nitrosense`

func main() {
	// The app runs elevated; only an elevated second instance can reach its window, so go through the
	// highest-privilege task install.ps1 registered. Falls through if the task is missing.
	if hidden(exec.Command("schtasks", "/run", "/tn", "new-nitrosense-open")).Run() == nil {
		return
	}
	// Older installs: start whatever is there directly.
	for _, name := range []string{"nitro-app.exe", "nitro-tray.exe"} {
		p := filepath.Join(InstallDir, name)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if name == "nitro-tray.exe" && running(name) {
			return // tray is already up; a second copy would fight it over the fans
		}
		cmd := exec.Command(p)
		cmd.Dir = InstallDir
		cmd.Start()
		return
	}
}

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return cmd
}

func running(image string) bool {
	out, _ := hidden(exec.Command("tasklist", "/FI", "IMAGENAME eq "+image, "/NH")).Output()
	return strings.Contains(strings.ToLower(string(out)), image)
}
