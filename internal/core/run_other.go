//go:build !windows

package core

import "os/exec"

func hide(*exec.Cmd) {}

func isAdmin() bool { return false }

func applyWindowsPower(profile) error { return nil }

func ultimateActive() bool { return false }
