//go:build !linux

package core

import "errors"

func currentLinuxProfile() (string, error) { return "", errors.New("linux only") }
func linuxSupportedOps() ([]int, error)    { return nil, errors.New("linux only") }
func setLinuxOperatingMode(int) error      { return errors.New("linux only") }
