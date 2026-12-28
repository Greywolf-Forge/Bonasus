//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "feature.h"
#include "plot_scene.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"unsafe"
)

type featureTagKey struct {
	kind, variety int
	reverse       bool
	tag           string
}

func (h *services) resetFeature(p gamecore.Provider, v *PlotVisual, ptr unsafe.Pointer) error {
	var a C.x5_feature_art
	var f C.x5_failure
	if C.x5_feature_source(p.Handle, p.Base, C.int(v.X), C.int(v.Y), C.int(v.Type), &a, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if ptr != a.holder || a.path == nil || a.quarter < 0 || a.quarter > 3 || math.IsNaN(float64(a.scale)) || math.IsInf(float64(a.scale), 0) {
		return errors.New("invalid source feature body")
	}
	path, e := h.codePage.Decode([]byte(C.GoString(a.path)))
	if e != nil {
		return e
	}
	if path == "" {
		return errors.New("empty SDK feature model")
	}
	var rev uint64 = 1
	if v.feature != nil {
		rev = v.feature.Revision + 1
	}
	v.featureEdits = v.featureEdits[:0]
	v.feature = &terrain.FeatureInstance{RenderPriority: int32(v.Type) + int32(v.Offset), Serial: v.Serial, Revision: rev, At: terrain.ArtPoint{X: v.X, Y: v.Y}, Model: terrain.ArtModel{Path: path, Rotation: int(a.quarter), Animated: a.animated != 0}, Scale: float32(math.Abs(float64(a.scale))), Light: int(a.light), Variety: int(a.variety), Type: v.Type}
	x5_plot_value(C.uintptr_t(activeClient.Load().token), ptr, C.X5_P_POSITION, 0, 0, 0)
	return h.noteMinimapPlot(v.X, v.Y)
}
func (h *services) featureTag(p gamecore.Provider, body *terrain.FeatureInstance, ptr *C.char, reverse bool) (string, error) {
	if ptr == nil {
		return "", errors.New("null feature tag")
	}
	k := featureTagKey{body.Type, body.Variety, reverse, C.GoString(ptr)}
	if v, ok := h.plots.featureTags[k]; ok {
		return v, nil
	}
	var out *C.char
	var f C.x5_failure
	if C.x5_feature_tag(p.Handle, p.Base, C.int(body.Type), C.int(body.Variety), truth(reverse), ptr, &out, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(out))
	s, e := h.codePage.Decode([]byte(C.GoString(out)))
	if e != nil {
		return "", e
	}
	if h.plots.featureTags == nil {
		h.plots.featureTags = make(map[featureTagKey]string)
	}
	h.plots.featureTags[k] = s
	return s, nil
}

//export x5_feature_command
func x5_feature_command(token C.uintptr_t, ptr unsafe.Pointer, op C.int, node, asset *C.char, visible C.int) {
	h := entityHost(token)
	if h == nil {
		return
	}
	v := h.plots.handles[ptr]
	if v == nil || v.feature == nil || v.Kind != C.X5_P_FEATURE {
		h.fail(errors.New("feature callback on unknown holder"))
		return
	}
	p := activeClient.Load().provider
	if op == C.X5_FEATURE_RESET {
		if e := h.resetFeature(p, v, ptr); e != nil {
			h.fail(e)
		}
		return
	}
	n, e := h.featureTag(p, v.feature, node, false)
	if e != nil {
		h.fail(e)
		return
	}
	edit := terrain.FeatureEdit{Node: n}
	switch op {
	case C.X5_FEATURE_VISIBILITY:
		edit.Operation = terrain.FeatureVisibility
		edit.Visible = visible != 0
	case C.X5_FEATURE_ADD, C.X5_FEATURE_TEXTURE:
		edit.Operation = terrain.FeatureAddModel
		if op == C.X5_FEATURE_TEXTURE {
			edit.Operation = terrain.FeatureSetTexture
		}
		edit.Asset, e = h.featureTag(p, v.feature, asset, false)
	default:
		e = fmt.Errorf("unknown feature operation %d", op)
	}
	if e != nil {
		h.fail(e)
		return
	}
	v.featureEdits = append(v.featureEdits, edit)
	v.feature.Revision++
	h.entities.visualRevision++
	if e := h.noteMinimapPlot(v.X, v.Y); e != nil {
		h.fail(e)
	}
}
func (v *PlotVisual) featureInstance() terrain.FeatureInstance {
	if v.feature.Edits.Len() != len(v.featureEdits) {
		v.feature.Edits = terrain.NewFeatureEdits(v.featureEdits)
	}
	r := *v.feature
	r.Root = v.Point
	return r
}
func (h *services) featureInstances() []terrain.FeatureInstance {

	if !h.render.live || !h.render.mask.Shows(presentation.RenderFeatureBody) {
		return nil
	}
	var out []terrain.FeatureInstance
	for _, v := range h.plots.handles {
		if v.feature != nil && !v.Hidden {
			out = append(out, v.featureInstance())
		}
	}
	slices.SortFunc(out, func(a, b terrain.FeatureInstance) int { return cmp.Compare(a.Serial, b.Serial) })
	return out
}

//export x5_plot_entity_position
func x5_plot_entity_position(token C.uintptr_t, ptr unsafe.Pointer) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	v := h.plots.handles[ptr]
	if v == nil {
		return 0
	}
	switch v.Kind {
	case C.X5_P_ROUTE, C.X5_P_FEATURE, C.X5_P_RIVER:
		x5_plot_value(token, ptr, C.X5_P_POSITION, 0, 0, 0)
		return 1
	}
	return 0
}
