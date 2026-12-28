//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "slices"

func (h *services) constructMapSign(r *mapSignRecord) error {
	if !h.plots.requested {
		r.value = committedSign(r.value)
		return nil
	}
	return r.constructPhysical(r.value.Caption)
}

func (h *services) initializeMapSigns() error {

	if !h.plots.requested {
		return nil
	}
	return h.signs.initializeCold(func(r *mapSignRecord) error {

		raw := slices.Clone(r.value.Caption)
		return r.constructPhysical(raw)
	})
}
