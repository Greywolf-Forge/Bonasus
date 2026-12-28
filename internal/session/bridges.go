//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "bridge_edges.h"
#include "plot_scene.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"math"
	"unsafe"
)

type bridgeManager struct {
	dirty  bool
	serial uint64
	scene  terrain.BridgeScene
}

//export x5_bridges_dirty
func x5_bridges_dirty(token C.uintptr_t) {
	h := entityHost(token)
	if h == nil {
		return
	}
	b := &h.plots.bridges
	b.scene.EngineInvalidations++
	if !b.dirty {
		b.dirty = true
		h.entities.visualRevision++
	}
}

func (h *services) bridgeEndpoint(v C.x5_bridge_endpoint) (terrain.BridgeEndpoint, *PlotVisual, error) {
	if v.route == nil {
		return terrain.BridgeEndpoint{}, nil, nil
	}
	r := h.plots.handles[v.route]
	at := terrain.ArtPoint{X: int(v.x), Y: int(v.y)}
	if r == nil || r.Kind != C.X5_P_ROUTE || r.route == nil || r.route.At != at {
		return terrain.BridgeEndpoint{}, nil, fmt.Errorf("SDK bridge endpoint %v has no matching selected route", at)
	}

	return terrain.BridgeEndpoint{At: at, Mask: r.route.Choice.ModelMask, Railroad: r.Type == 1}, r, nil
}

func (h *services) bridgeScene(p gamecore.Provider) (terrain.BridgeScene, error) {
	b := &h.plots.bridges
	if !b.dirty {
		return b.scene, nil
	}
	var edges C.x5_bridge_edges
	var f C.x5_failure
	if C.x5_bridge_scan(p.Handle, p.Base, &edges, &f) == 0 {
		return terrain.BridgeScene{}, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_bridge_scan_drop(edges.owner)
	previous := make(map[terrain.BridgeKey]bool, len(b.scene.Instances))
	for _, r := range b.scene.Instances {
		previous[r.BridgeKey] = true
	}
	var added []terrain.BridgeInstance
	seen := make(map[terrain.BridgeKey]bool, len(previous))
	nextSerial := b.serial
	for _, edge := range unsafe.Slice(edges.edges, int(edges.count)) {
		own, one, e := h.bridgeEndpoint(edge.own)
		if e != nil {
			return terrain.BridgeScene{}, e
		}
		other, two, e := h.bridgeEndpoint(edge.other)
		if e != nil {
			return terrain.BridgeScene{}, e
		}
		key, ok := terrain.BridgeEdge(edge.south != 0, edge.display != 0, own, other)
		if !ok {
			continue
		}

		key.ArtKey = key.Art.Tag()
		if key.Art != terrain.BridgeDock {
			key.ArtKey, e = h.engineSettings.ArtKey("BridgeArtKeys", two.Type, key.ArtKey)
			if e != nil {
				return terrain.BridgeScene{}, e
			}
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		if previous[key] {
			continue
		}
		tag := key.ArtKey
		path, e := MiscPath(p, tag)
		if e != nil {
			return terrain.BridgeScene{}, e
		}
		info, e := MiscEffect(p, tag)
		if e != nil {
			return terrain.BridgeScene{}, e
		}
		if nextSerial == math.MaxUint64 {
			return terrain.BridgeScene{}, errors.New("bridge allocation identity exhausted")
		}
		nextSerial++
		row := terrain.BridgeInstance{BridgeKey: key, Serial: nextSerial, Model: path, Scale: info.Scale, PlotSize: info.PlotSize}
		route := one
		if key.Direction == 0 || key.Direction == 6 {
			route = two
		}
		point := route.Point
		half := row.PlotSize * .5
		switch key.Direction {
		case 0:
			point[1] += half
		case 2:
			point[0] += half
		case 4:
			point[1] -= half
		case 6:
			point[0] -= half
		}
		point[2], e = h.landscape.HeightAt(point, true)
		if e != nil {
			return terrain.BridgeScene{}, e
		}
		point[2] += route.route.Bias
		row.Point = point
		added = append(added, row)
	}

	next := make([]terrain.BridgeInstance, 0, len(seen))
	for _, old := range b.scene.Instances {
		if seen[old.BridgeKey] {
			next = append(next, old)
		}
	}
	b.scene.Instances = append(next, added...)
	b.scene.Rebuilds++
	b.serial = nextSerial
	b.dirty = false
	return b.scene, nil
}
