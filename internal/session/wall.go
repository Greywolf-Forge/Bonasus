//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "wall.h"
*/
import "C"
import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/save"
	"bonasusx5/internal/terrain"
)

type WallRequest struct {
	sdk                                    uintptr
	Owner, City, X, Y, Area, Width, Height int
	Entity                                 uint64
	Add                                    bool
	Border                                 []presentation.WallVertex `json:",omitempty"`
	TraceError                             string                    `json:",omitempty"`
}
type WallActivity struct {
	Pending, Vertices, Emitted int
	Last                       WallRequest
}
type wallState struct {
	changing, loading, restored bool
	templates                   map[string]wallTemplate
	lights                      map[string]nap.StaticLightRig
	serial                      uint64
	groups                      []terrain.WallGroup
	archive                     *save.WallArchive
	opaque                      bool
	pending                     []WallRequest
	receipt                     *WallActivity
}

func (s *wallState) activity() *WallActivity {
	if s.receipt == nil {
		return nil
	}
	row := *s.receipt
	return &row
}

func (h *services) wallEntity(sdk uintptr, holder unsafe.Pointer, graphics bool) (uint64, error) {
	stored := h.entities.bySDK[sdk]
	if sdk != 0 && holder == nil && stored == nil && !graphics && !h.plots.requested && !h.plots.live && !h.render.live {
		return 0, nil
	}
	b := h.entities.byHolder[holder]
	if sdk == 0 || holder == nil || stored != holder || b == nil || b.sdk != sdk || b.Kind != CityEntity || b.Serial == 0 {
		return 0, errors.New("Great Wall requires the matching live city entity")
	}
	return b.Serial, nil
}

//export x5_wall_request
func x5_wall_request(token C.uintptr_t, id C.uintptr_t, add C.int, city *C.x5_wall_city, tiles *C.x5_wall_plot, count C.size_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	serial, err := h.wallEntity(uintptr(id), city.entity, city.graphics != 0)
	if err != nil {
		h.fail(err)
		return 0
	}
	r := WallRequest{sdk: uintptr(id), Owner: int(city.owner), City: int(city.city), X: int(city.x), Y: int(city.y), Area: int(city.area), Width: int(city.width), Height: int(city.height), Entity: serial, Add: add != 0}
	if r.Add {
		grid := presentation.WallGrid{Width: r.Width, Height: r.Height, WrapX: city.wrap_x != 0, WrapY: city.wrap_y != 0, Plots: make([]presentation.WallTile, int(count))}
		for i, t := range unsafe.Slice(tiles, int(count)) {
			grid.Plots[i] = presentation.WallTile{Owner: int32(t.owner), Area: int32(t.area)}
		}
		for i := range grid.DX {
			grid.DX[i] = int(city.dx[i])
			grid.DY[i] = int(city.dy[i])
		}
		var e error
		r.Border, e = grid.WallBoundary(r.X, r.Y, r.Owner, r.Area)
		if e != nil {
			r.TraceError = e.Error()
		}
		if !h.plots.live {
			h.walls.pending = append(h.walls.pending, r)
		}
	}

	if h.plots.live {
		if err := h.changeWall(activeClient.Load().provider, r); err != nil {
			h.fail(err)
			return 0
		}
	} else if !r.Add {
		if h.walls.opaque {
			h.fail(errors.New("Great Wall removal requires the saved Sign/Line manager layout"))
			return 0
		}
		h.walls.archive.Sink(int32(r.Owner), int32(r.City))
	}
	summary := r
	summary.Border = nil
	a := &WallActivity{Pending: len(h.walls.pending), Vertices: len(r.Border), Last: summary}
	for _, v := range r.Border {
		if v.Emits {
			a.Emitted++
		}
	}
	h.walls.receipt = a
	return 1
}

func PendingWallRequests(p gamecore.Provider) ([]WallRequest, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	out := make([]WallRequest, len(h.walls.pending))
	for i, r := range h.walls.pending {
		out[i] = r
		out[i].Border = append([]presentation.WallVertex(nil), r.Border...)
	}
	return out, nil
}

func CurrentWallGeometry(p gamecore.Provider, index int) ([]save.WallLine, [][3]int32, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, nil, e
	}
	return h.walls.archive.Geometry(index)
}

func CaptureInterface(p gamecore.Provider, prior []byte) ([]byte, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if h.walls.changing || h.walls.loading {
		return nil, errors.New("Great Wall save during an incomplete graphical change")
	}
	if h.walls.archive != nil {
		if err := h.syncWallArchive(); err != nil {
			return nil, err
		}
		return h.captureMapManagers(h.walls.archive.Bytes())
	}
	if prior != nil {
		return h.captureSigns(prior)
	}

	return h.captureMapManagers(new(save.WallArchive).Bytes())
}

func (h *services) captureMapManagers(wall []byte) ([]byte, error) {
	data, err := h.lines.saved.WithWall(wall, len(h.score.stamps))
	if err != nil {
		return nil, err
	}
	return h.captureSigns(data)
}
