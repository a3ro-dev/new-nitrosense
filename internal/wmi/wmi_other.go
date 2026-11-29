//go:build !windows

package wmi

import "errors"

// New is Windows-only.
func New() (*Client, error) { return nil, errors.New("wmi backend is Windows-only") }
