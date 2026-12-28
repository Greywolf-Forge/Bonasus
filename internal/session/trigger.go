//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "trigger.h"
*/
import "C"
import (
	"bonasusx5/internal/async"
	"bonasusx5/internal/configfile"
	"bonasusx5/internal/gamecore"
	"errors"
	"math"
)

type triggerState struct {
	ordinaryEffects        ordinaryEffectSlot
	applicationINI         *configfile.Selected
	initialFullscreen      *bool
	fullscreenProfileBound bool
	graphicsPreferences    []bool
	graphicsLevel          *int32
	lastTriggered          TriggeredEffect
	triggerFeed            *async.Inbox[TriggeredEffect]
	triggerCapture         *[]TriggeredEffect
}

func BindGraphicsOptions(p gamecore.Provider, values []bool, level int32) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.postMenu && h.graphicsPreferences != nil && len(values) != len(h.graphicsPreferences) {
		return errors.New("PFL graphics option count differs from the active SDK")
	}
	if h.initialFullscreen != nil && !h.fullscreenProfileBound {
		if len(values) <= 8 {
			return errors.New("PFL omits the fullscreen ABI ordinal")
		}
		values[8] = *h.initialFullscreen
		h.fullscreenProfileBound = true
	}
	h.graphicsLevel = &level
	h.graphicsPreferences = values
	return nil
}

//export x5_graphics_option
func x5_graphics_option(token C.uintptr_t, option C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	i := int(option)
	if i < 0 || i >= len(h.graphicsPreferences) {
		h.fail(errors.New("graphic option outside active PFL/XML table"))
		return -1
	}
	return truth(h.graphicsPreferences[i])
}

//export x5_effect_emit
func x5_effect_emit(token C.uintptr_t, id C.int, name, path *C.char, scale, rate C.float, projectile C.int, x, y, z, rotation C.float) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	tag, err := h.codePage.Decode([]byte(C.GoString(name)))
	if err != nil {
		h.fail(err)
		return 0
	}
	file, err := h.codePage.Decode([]byte(C.GoString(path)))
	if err != nil {
		h.fail(err)
		return 0
	}
	if h.lastTriggered.Sequence == math.MaxUint64 {
		h.fail(errors.New("effect sequence exhausted"))
		return 0
	}
	event := TriggeredEffect{h.lastTriggered.Sequence + 1, int(id), tag, file, float32(scale), float32(rate), projectile != 0, [3]float32{float32(x), float32(y), float32(z)}, float32(rotation)}
	client := activeClient.Load()
	if client == nil || client.host != h {
		h.fail(errors.New("ordinary trigger lost its active SDK owner"))
		return 0
	}
	if err = h.publishTriggeredEffect(client.provider, event); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

func (h *services) publishTriggeredEffect(p gamecore.Provider, event TriggeredEffect) error {
	if event.ID < 0 || event.Type == "" || event.Path == "" ||
		!effectFinite(event.Scale) || !effectFinite(event.UpdateRate) || !effectFinite(event.Rotation) {
		return errors.New("invalid triggered effect definition or rotation")
	}
	if h.plots.requested {
		created, err := h.constructOrdinaryEffect(p, event)
		if err != nil || !created {
			return err
		}
	} else {
		if err := Check(p); err != nil {
			return err
		}
		if _, err := ordinaryEffectPlacement(event.Point, 0); err != nil {
			return err
		}
	}
	h.lastTriggered = event
	if h.triggerFeed != nil {
		h.triggerFeed.Post(event)
	}
	if h.triggerCapture != nil {
		*h.triggerCapture = append(*h.triggerCapture, event)
	}
	return nil
}

func ReadLastEffect(p gamecore.Provider) (*TriggeredEffect, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if h.lastTriggered.Sequence == 0 {
		return nil, nil
	}
	event := h.lastTriggered
	return &event, nil
}
