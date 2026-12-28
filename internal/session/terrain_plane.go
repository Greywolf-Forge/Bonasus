//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "terrain_view.h"
*/
import "C"

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

func (h *services) terrainPlaneSources(p gamecore.Provider) (*terrain.PlaneSet, error) {
	var row C.x5_terrain_plane_info
	var failure C.x5_failure
	read := func(index int) error {
		if C.x5_terrain_plane_v1(p.Handle, p.Base, C.int32_t(index), &row, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		return Check(p)
	}
	if err := read(-1); err != nil {
		return nil, err
	}
	infos := make([]terrain.PlaneInfo, int(row.count))
	for i := range infos {
		if err := read(i); err != nil {
			return nil, fmt.Errorf("terrain plane %d: %w", i, err)
		}
		if int(row.count) != len(infos) {
			return nil, errors.New("terrain plane table changed during landscape setup")
		}
		infos[i].Z = float32(row.z)
		if row.visible == 0 {
			continue
		}
		if row.texture == nil {
			return nil, fmt.Errorf("visible terrain plane %d has no texture", i)
		}
		path, err := h.codePage.Decode([]byte(C.GoString(row.texture)))
		if err != nil {
			return nil, fmt.Errorf("terrain plane %d texture: %w", i, err)
		}
		infos[i] = terrain.PlaneInfo{
			Visible: true, Ground: row.ground != 0, Texture: path, Z: float32(row.z),
			Alpha: float32(row.alpha), CloseAlpha: float32(row.close_alpha),
			Scaling: [2]float32{float32(row.scale_u), float32(row.scale_v)},
			Scroll:  [2]float32{float32(row.rate_u), float32(row.rate_v)},
			Fog:     terrain.PlaneFog(row.fog),
		}
	}
	return terrain.NewPlaneSet(infos)
}
