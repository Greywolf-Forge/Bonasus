//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "fog_map.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
	"image"
)

func (h *services) initFog(p gamecore.Provider) error {
	for _, key := range [...]string{"FOW_WAS_VISIBLE_COLOR", "FOW_MINIMAP_WAS_VISIBLE_COLOR"} {
		switch h.defineTypes[key] {
		case "float", "string":
		default:
			return fmt.Errorf("invalid fog define %s", key)
		}
	}
	var w, height, wx, wy C.int
	var seen, dark C.float
	var fail C.x5_failure
	if C.x5_fog_geometry(p.Handle, p.Base, &w, &height, &wx, &wy, &seen, &dark, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	f, err := presentation.NewMinimapFog(image.Pt(int(w), int(height)), wx != 0, wy != 0, float32(seen), float32(dark))
	if err != nil {
		return err
	}
	f.SetMode(h.plots.fogMode)
	h.plots.fog = f
	h.plots.markView, h.plots.markRevision = nil, 0
	h.plots.highlight = nil
	h.plots.layers = presentation.NewPlotLayers(f.Size(), wx != 0, wy != 0)
	return Check(p)
}

func fogModeFromSDK(raw int) (presentation.FogOfWarMode, error) {
	switch raw {
	case 0:
		return presentation.FogOfWarOff, nil
	case 1:
		return presentation.FogOfWarUnexplored, nil
	case 2:
		return presentation.FogOfWarNoVis, nil
	default:
		return presentation.FogOfWarUnexplored, fmt.Errorf("unknown SDK FogOfWarModeTypes %d", raw)
	}
}

func fogModeToSDK(mode presentation.FogOfWarMode) int {
	switch mode {
	case presentation.FogOfWarOff:
		return 0
	case presentation.FogOfWarNoVis:
		return 2
	default:
		return 1
	}
}

//export x5_fog_stack
func x5_fog_stack(token C.uintptr_t, op, rawMode C.int, out *C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	popped, ok := h.fogStackOp(int(op), int(rawMode))
	if !ok {
		return 0
	}
	if out != nil {
		*out = C.int(popped)
	}
	return 1
}

func (h *services) fogStackOp(op, rawMode int) (int, bool) {
	switch op {
	case int(C.X5_FOG_PUSH):
		mode, err := fogModeFromSDK(rawMode)
		if err != nil {
			h.fail(err)
			return 0, false
		}
		h.plots.fogStack = append(h.plots.fogStack, mode)
		return 0, true
	case int(C.X5_FOG_POP):
		popped := presentation.FogOfWarUnexplored
		if n := len(h.plots.fogStack); n > 0 {
			popped = h.plots.fogStack[n-1]
			h.plots.fogStack = h.plots.fogStack[:n-1]
		}
		return fogModeToSDK(popped), true
	case int(C.X5_FOG_APPLY):
		next := presentation.FogOfWarUnexplored
		if n := len(h.plots.fogStack); n > 0 {
			next = h.plots.fogStack[n-1]
		}
		h.plots.fogMode = next
		if h.plots.fog != nil {
			h.plots.fog.SetMode(next)
		}
		return 0, true
	default:
		h.fail(errors.New("unknown FogOfWar stack operation"))
		return 0, false
	}
}

func FogOfWarMode(p gamecore.Provider) (presentation.FogOfWarMode, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return presentation.FogOfWarUnexplored, err
	}
	return h.plots.fogMode, nil
}

//export x5_fog_source
func x5_fog_source(token C.uintptr_t, raw C.uint32_t, value C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if h.plots.fog == nil {
		h.fail(errors.New("SDK visibility setter outside its graphical landscape"))
		return 0
	}
	if e := h.plots.fog.Set(uint32(raw), byte(value)); e != nil {
		h.fail(e)
		return 0
	}
	return 1
}

func UpdateInterfaceFog(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if !h.plots.live || !h.interfaceBits[1] {
		return nil
	}
	var fail C.x5_failure
	if C.x5_fog_map_update(p.Handle, p.Base, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	if e = Check(p); e != nil {
		return e
	}
	h.setDirty(1, false)
	return nil
}
func PublishMinimapFog(p gamecore.Provider, write func(int, int, float32) error) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if !h.plots.live {
		return nil
	}
	if h.plots.fog == nil {
		return errors.New("graphical landscape has no live fog source")
	}
	return h.plots.fog.Publish(write)
}
