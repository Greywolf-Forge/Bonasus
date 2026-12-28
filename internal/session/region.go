//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "region.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/terrain"
	"errors"
	"unsafe"
)

//export x5_rebuild_region
func x5_rebuild_region(token C.uintptr_t, x, y, heights, textures, all C.int) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	grid, ok := h.landscape.(*terrain.Relief)

	if !ok {
		return 1
	}
	area, err := grid.PlotRegion(int(x), int(y), all != 0)
	if err != nil {
		h.fail(err)
		return 0
	}
	if heights != 0 {
		n := area.Dx() * area.Dy()
		data := C.calloc(C.size_t(n), C.sizeof_x5_patch_source)
		if data == nil {
			h.fail(errors.New("allocation for SDK plot update failed"))
			return 0
		}
		defer C.free(data)
		out := unsafe.Slice((*C.x5_patch_source)(data), n)
		var f C.x5_failure
		p := activeClient.Load().provider
		if C.x5_region_source(p.Handle, p.Base, C.int(area.Min.X), C.int(area.Min.Y), C.int(area.Max.X), C.int(area.Max.Y), &out[0], C.size_t(n), &f) == 0 {
			h.fail(errors.New(C.GoString(&f.text[0])))
			return 0
		}
		next, e := grid.RebuildRegion(area, func(col, row int) ([4]*terrain.HeightPlot, *terrain.RiverChoice, error) {
			q := out[(row-area.Min.Y)*area.Dx()+col-area.Min.X]
			var corners [4]*terrain.HeightPlot
			for i, v := range q.corners {
				if uint(q.present)&(1<<i) != 0 {
					corners[i] = &terrain.HeightPlot{Kind: int(v.kind), Water: v.water != 0}
				}
			}
			var choice *terrain.RiverChoice
			if q.symbol != nil {
				v := h.plots.handles[q.symbol]
				if v == nil || v.river == nil {
					return corners, nil, errors.New("SDK landscape contains detached river holder")
				}
				choice = &v.river.Choice
			}
			return corners, choice, nil
		})
		if e != nil {
			h.fail(e)
			return 0
		}
		h.landscape = next
	}
	if heights != 0 || textures != 0 {
		h.entities.visualRevision++
	}
	return 1
}
