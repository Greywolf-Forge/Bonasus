//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "flag.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"errors"
)

func CaptureFlag(p gamecore.Provider, player int32) (gfc.FlagAppearance, error) {
	return captureFlag(p, player, true)
}

func captureFlag(p gamecore.Provider, player int32, full bool) (v gfc.FlagAppearance, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return
	}
	var src C.x5_flag_palette
	var failure C.x5_failure
	var accepted C.int
	if full {
		accepted = C.x5_flag_appearance(p.Handle, p.Base, C.int32_t(player), &src, &failure)
	} else {
		accepted = C.x5_flag_art(p.Handle, p.Base, C.int32_t(player), &src, &failure)
	}
	if accepted == 0 {
		return v, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_flag_release(src.storage)
	if err = Check(p); err != nil {
		return
	}
	if h.graphicsLevel != nil {
		v.GraphicsKnown = true
		v.GraphicsLevel = *h.graphicsLevel
	}
	v.Player = player
	v.Era, v.EraCount = int32(src.era), int32(src.eras)
	if v.EraCount <= 0 || v.Era < -1 || v.Era >= v.EraCount {
		return v, errors.New("flag era outside the active SDK catalog")
	}
	eraGroup := 0
	switch {
	case v.Era > v.EraCount/2:
		eraGroup = 2
	case v.Era > v.EraCount/4:
		eraGroup = 1
	}
	stock := [...]string{"ART_UNITGROUP_FLAG_ANCIENT", "ART_UNITGROUP_FLAG_MEDIEVAL", "ART_UNITGROUP_FLAG_MODERN"}
	v.ArtType, err = h.engineSettings.ArtKey("FlagArtKeys", eraGroup, stock[eraGroup])
	if err != nil {
		return v, err
	}
	art, err := MiscEffect(p, v.ArtType)
	if err != nil {
		return v, err
	}
	v.KFM = art.KFM
	if !full {
		return v, nil
	}
	v.PlayerColor, v.PrimaryColor, v.SecondaryColor = int32(src.palette), int32(src.primary), int32(src.secondary)
	v.White = src.white != 0
	if v.White {
		v.PrimaryColor = int32(src.white_index)
	}
	if v.Primary, err = InfoColor(p, v.PrimaryColor); err != nil {
		return
	}
	if v.Secondary, err = InfoColor(p, v.SecondaryColor); err != nil {
		return
	}
	v.Decal, err = wideText(src.decal, src.length)
	return
}
