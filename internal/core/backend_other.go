//go:build !linux

package core

import "errors"

func newLinuxBackend() (backend, error) {
	return nil, errors.New("linux backend is only supported on Linux")
}
