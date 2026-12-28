//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "slices"

func snapshotUnitBody(source *UnitBody) *UnitBody {
	if source == nil {
		return nil
	}
	copy := *source
	copy.Members = slices.Clone(source.Members)
	copy.Warmups = slices.Clone(source.Warmups)
	if source.Health != nil {
		health := *source.Health
		copy.Health = &health
	}
	if source.runtime != nil {
		copy.Current = source.runtime.publication
	}
	copy.runtime = nil
	return &copy
}
