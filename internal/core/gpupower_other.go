//go:build !windows

package core

import "errors"

func gpuPnP() (int, string, string, error) { return 0, "", "", errors.New("dGPU power state is Windows-only") }
