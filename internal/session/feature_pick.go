//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "feature.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type featurePickState struct {
	revision uint64
	tree     *nap.ModelTree
	mesh     *nap.PickMesh
	dynamic  bool
	eye      nap.NIFVec3
	basis    nap.NIFMatrix3Raw
}

func (h *services) featureRig(path string) (*nap.Rig, error) {
	if rig := h.plots.featureRigs[path]; rig != nil {
		return rig, nil
	}
	rig, _, err := nap.LoadRig(h.catalog, path)
	if err != nil {
		return nil, err
	}
	if h.plots.featureRigs == nil {
		h.plots.featureRigs = make(map[string]*nap.Rig)
	}
	h.plots.featureRigs[path] = rig
	return rig, nil
}

func (h *services) featureHit(v *PlotVisual, view GroundProjection, x, y int) ([]string, error) {
	if x < 0 || y < 0 || x >= view.ClientW || y >= view.ClientH || (view.Perspective == nil && view.Scale <= 0) || v.feature.Scale == 0 {
		return nil, nil
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return nil, errors.New("feature pick needs the graphical landscape")
	}
	r := v.featureInstance()
	state := v.featurePick
	if state == nil || state.revision != r.Revision {
		tree, err := r.ModelTree(h.featureRig)
		if err != nil {
			return nil, err
		}
		state = &featurePickState{tree: tree, revision: r.Revision}
		for _, part := range tree.Parts {
			state.dynamic = state.dynamic || part.NeedsCameraUpdate()
		}
		v.featurePick = state
	}
	plot := relief.PlotSize()
	eye := view.CameraEye(plot)
	actor := r.Transform()
	forward, up, right := view.CameraAxes()
	camera, basis := actor.Camera(eye, forward, up, right)
	if state.mesh == nil || state.dynamic && (state.eye != camera || state.basis != basis) {
		for _, part := range state.tree.Parts {
			if state.mesh != nil && !part.NeedsCameraUpdate() {
				continue
			}
			if part.Pose.RequiresCamera() {
				part.Pose.Viewpoint = &camera
				part.Pose.CameraBasis = &basis
			}
			if err := part.Apply(); err != nil {
				return nil, err
			}
		}
		state.mesh = state.tree.SnapshotPick()
		state.eye, state.basis = camera, basis
	}
	origin, direction, hit := view.GroundRay(float32(x), float32(y), plot)
	if !hit {
		return nil, nil
	}
	return state.mesh.HitWorld(actor, origin, direction), nil
}

//export x5_pick_feature_tag
func x5_pick_feature_tag(token C.uintptr_t, ptr unsafe.Pointer, x, y C.int) *C.char {
	h := entityHost(token)
	if h == nil || ptr == nil {
		return nil
	}
	v := h.plots.handles[ptr]
	if v == nil || v.feature == nil {
		h.fail(errors.New("pick on unknown feature"))
		return nil
	}
	sample := h.currentHover()
	if sample == nil {
		return nil
	}
	names, err := h.featureHit(v, sample.View, int(x), int(y))
	if err != nil {
		h.fail(err)
		return nil
	}
	p := activeClient.Load().provider
	for _, name := range names {
		node := C.CString(name)
		tag, err := h.featureTag(p, v.feature, node, true)
		C.free(unsafe.Pointer(node))
		if err != nil {
			h.fail(err)
			return nil
		}
		if tag != "" {
			raw, err := h.codePage.Encode(tag)
			if err != nil {
				h.fail(err)
				return nil
			}
			return C.CString(raw)
		}
	}
	return nil
}
