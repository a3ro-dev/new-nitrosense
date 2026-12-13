//go:build !windows

package main

import "os/exec"

func errorBox(title, text string) {
	if p, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command(p, "-u", "critical", title, text).Start()
	}
}
