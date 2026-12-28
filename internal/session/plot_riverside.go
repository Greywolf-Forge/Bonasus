//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "plot_art.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

func (h *services) plotRiversideSource(p gamecore.Provider, o plotFallbackBorrow) *terrain.PlotRiversideSource {
	fact := func(direction int, query C.int) (int, error) {
		var value C.int
		err := h.plotFallbackCall(p, o, func() error {
			var f C.x5_failure
			if C.x5_plot_river_fact_v1(p.Handle, p.Base, C.uintptr_t(o.binding.sdk), C.int(direction), query, &value, &f) == 0 {
				return errors.New(C.GoString(&f.text[0]))
			}
			return nil
		})
		return int(value), err
	}
	return &terrain.PlotRiversideSource{
		PlotSize: func() (float32, error) {
			var size C.float
			err := h.plotFallbackCall(p, o, func() error {
				var f C.x5_failure
				if C.x5_plot_river_size_v1(p.Handle, p.Base, &size, &f) == 0 {
					return errors.New(C.GoString(&f.text[0]))
				}
				return nil
			})
			return float32(size), err
		},
		Crossing: func(direction int) (bool, error) {
			value, err := fact(direction, C.X5_PLOT_CROSSING)
			return value != 0, err
		},
		NeighborSameImprovement: func(direction int) (bool, error) {
			value, err := fact(direction, C.X5_PLOT_NEIGHBOR_IMPROVEMENT)
			if err != nil {
				return false, err
			}
			return value == o.layout.Improvement, nil
		},
		Clockwise: func(direction int) (bool, error) {
			value, err := fact(direction, C.X5_PLOT_CLOCKWISE)
			return value != 0, err
		},
	}
}
