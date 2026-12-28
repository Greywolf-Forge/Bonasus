//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "culture.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"errors"
	"math"
	"slices"
	"unsafe"
)

func CultureBorders(p gamecore.Provider, s *terrain.Surface) (out *terrain.CultureBorders, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if !h.plots.live || s.IsMinimapBase() {
		return nil, nil
	}
	fog := s.Fog()
	player, team := fog.Perspective()
	viewer := [2]int{player, team}
	prior := h.plots.culture
	if prior != nil && !h.dirtyEngine[3] && viewer == h.plots.cultureViewer {
		return prior, nil
	}
	if h.dirtyEngine == nil {
		h.dirtyEngine = make(map[int32]bool)
	}
	delete(h.dirtyEngine, 3)
	defer func() {
		if err != nil {
			h.dirtyEngine[3] = true
		}
	}()
	n := fog.Size()
	if n.X > math.MaxInt-2 || n.Y > math.MaxInt-2 || n.X+2 > math.MaxInt/(n.Y+2) {
		return nil, errors.New("culture grid exceeds address space")
	}
	raw := make([]C.x5_culture_cell, (n.X+2)*(n.Y+2))
	var fail C.x5_failure
	if C.x5_culture_cells(p.Handle, p.Base, C.int(n.X), C.int(n.Y), C.int(team), unsafe.SliceData(raw), C.size_t(len(raw)), &fail) == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	colors := make(map[int32][4]float32)
	cells := make([]terrain.CultureCell, len(raw))
	for i, v := range raw {
		c := &cells[i]
		c.Water = v.water != 0
		if v.owner != -1 {
			key := int32(v.owner)
			color, ok := colors[key]
			if !ok {
				color, e = primaryPlayerColor(p, key)
				if e != nil {
					return nil, e
				}
				colors[key] = color
			}
			c.Color = color
		}
		if v.river != nil {
			r := h.plots.handles[v.river]
			if r == nil {
				return nil, errors.New("culture plot references detached river")
			}
			if r.river != nil {
				c.River = &r.river.Choice
			}
		}
	}
	wx, wy := fog.Wrapping()
	next, e := terrain.BuildCulture(n.X, n.Y, wx, wy, cells, &h.graphicsCRT)
	if e != nil {
		return nil, e
	}
	if e = Check(p); e != nil {
		return nil, e
	}
	if prior != nil && viewer == h.plots.cultureViewer && slices.Equal(prior.Pieces, next.Pieces) {
		next = prior
	}
	h.plots.culture, h.plots.cultureViewer = next, viewer
	return next, nil
}
