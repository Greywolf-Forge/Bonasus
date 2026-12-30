//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "route.h"
#include "plot_scene.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"sort"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

type routeModels struct {
	table *terrain.RouteTable
	err   error
}

func (h *services) prepareRouteModels(p gamecore.Provider) {
	if h.plots.routes == nil {
		t, err := h.buildRouteTable(p)
		h.plots.routes = &routeModels{table: t, err: err}
	}
}

func (h *services) buildRouteTable(p gamecore.Provider) (*terrain.RouteTable, error) {
	var count, types C.int
	var f C.x5_failure
	if C.x5_route_counts(p.Handle, p.Base, &types, &count, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if count < 0 {
		return nil, errors.New("negative SDK route model count")
	}
	rows := make([]terrain.RouteDefinition, int(count))
	for i := range rows {
		var r C.x5_route_row
		if C.x5_route_definition(p.Handle, p.Base, C.int(i), &r, &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		d := &rows[i]
		d.Route, d.Animated = int(r._type), r.animated != 0
		for _, pair := range []struct {
			input *C.char
			out   *string
		}{{r.path, &d.File}, {r.late, &d.LateFile}, {r.connect, &d.Connect}, {r.model, &d.ModelConnect}, {r.turns, &d.Rotations}} {
			if pair.input == nil {
				return nil, fmt.Errorf("SDK route %d has null field", i)
			}
			s, e := h.codePage.Decode([]byte(C.GoString(pair.input)))
			if e != nil {
				return nil, e
			}
			*pair.out = s
		}
	}

	found := make(map[string]bool)
	exists := func(path string) (bool, error) {
		if ok, known := found[path]; known {
			return ok, nil
		}
		ok, err := h.catalog.MountedAssetExists(path)
		if err == nil {
			found[path] = ok
		}
		return ok, err
	}
	return terrain.NewRouteTable(int(types), rows, exists)
}
func (h *services) routeSource(p gamecore.Provider, v *PlotVisual, ptr unsafe.Pointer, neighbors bool) (C.x5_route_plot, error) {
	var src C.x5_route_plot
	var f C.x5_failure
	if C.x5_route_observe(p.Handle, p.Base, C.int(v.X), C.int(v.Y), truth(neighbors), &src, &f) == 0 {
		return src, errors.New(C.GoString(&f.text[0]))
	}
	if src.holder != ptr {
		return src, errors.New("SDK route backlink differs from live Go holder")
	}
	return src, nil
}
func (h *services) loadRoute(p gamecore.Provider, v *PlotVisual, ptr unsafe.Pointer) error {
	h.prepareRouteModels(p)
	if err := h.plots.routes.err; err != nil {
		return err
	}
	t := h.plots.routes.table
	src, e := h.routeSource(p, v, ptr, true)
	if e != nil {
		return e
	}
	var adj, cross [8]bool
	for i := range adj {
		adj[i], cross[i] = src.adjacent[i] != 0, src.crossing[i] != 0
	}
	key := terrain.RouteKey(v.Type, adj, cross)
	choice, e := t.SelectFrom(key, src.late != 0, v.X, v.Y, &h.graphicsCRT)
	if e != nil {
		return e
	}
	var pos C.x5_plot_point
	var f C.x5_failure
	if C.x5_plot_position_source(p.Handle, p.Base, C.int(v.X), C.int(v.Y), 0, 0, &pos, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	point := [3]float32{float32(pos.x), float32(pos.y), 0}
	point[2], e = h.landscape.HeightAt(point, true)
	if e != nil {
		return e
	}
	v.route = &terrain.RouteInstance{RenderPriority: int32(v.Type) + int32(v.Offset), Choice: choice, Key: key, At: terrain.ArtPoint{X: v.X, Y: v.Y}, Serial: v.Serial, Bias: float32(src.bias), Root: point}
	h.plots.bridges.dirty = true
	v.Point = point
	v.Positioned++
	return h.markPlotTexture(v.X, v.Y)
}

func (h *services) routeEra(v *PlotVisual, ptr unsafe.Pointer) error {
	if v.route == nil {
		return errors.New("route era callback before its first source model")
	}
	p := activeClient.Load().provider
	s, e := h.routeSource(p, v, ptr, false)
	if e != nil {
		return e
	}
	if s.late == 0 || v.route.Choice.Late {
		return nil
	}
	if e = h.loadRoute(p, v, ptr); e != nil {
		return e
	}
	v.Era++
	h.entities.visualRevision++
	return nil
}

func (h *services) routeInstances() []terrain.RouteInstance {
	var rows []terrain.RouteInstance
	for _, v := range h.plots.handles {
		if v.route != nil && !v.Hidden {
			r := *v.route
			r.Root = v.Point
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Serial < rows[j].Serial })
	return rows
}
