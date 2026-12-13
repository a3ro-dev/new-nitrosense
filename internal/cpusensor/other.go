//go:build !windows && !linux

package cpusensor

import "fmt"

// Open always fails off Windows/Linux.
func Open() (*Sensor, error) { return nil, fmt.Errorf("%w: unsupported OS", ErrUnavailable) }
