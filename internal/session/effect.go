//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "figures.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"unsafe"
)

type EffectArt struct {
	Tag, KFM, NIF   string
	Scale, PlotSize float32
}

func MiscEffect(p gamecore.Provider, tag string) (EffectArt, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return EffectArt{}, err
	}
	t := C.CString(tag)
	defer C.free(unsafe.Pointer(t))
	var e C.x5_failure
	var v C.x5_effect_art
	if C.x5_misc_effect(p.Handle, p.Base, t, &v, &e) == 0 {
		return EffectArt{}, errors.New(C.GoString(&e.text[0]))
	}
	if err = Check(p); err != nil {
		return EffectArt{}, err
	}
	file, err := h.codePage.Decode([]byte(C.GoString(v.kfm)))
	if err != nil {
		return EffectArt{}, err
	}
	nif, err := h.codePage.Decode([]byte(C.GoString(v.nif)))
	return EffectArt{Tag: tag, KFM: file, NIF: nif, Scale: float32(v.scale), PlotSize: float32(v.plot_size)}, err
}
