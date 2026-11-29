package main

import "github.com/a3ro-dev/new-nitrosense/internal/core"

// newService returns the demo service with --dev-fake (development only), else the real one.
func newService(fake bool, backend string) (core.Service, error) {
	if fake {
		return core.NewFake(), nil
	}
	return core.New(backend)
}
