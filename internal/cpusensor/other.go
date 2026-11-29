//go:build !windows

package cpusensor

import "fmt"

// Open always fails off Windows: PawnIO is a Windows driver.
func Open() (*Sensor, error) { return nil, fmt.Errorf("%w: Windows only", ErrUnavailable) }
