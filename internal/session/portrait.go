//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "portrait.h"
#include "plot_art.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"errors"
)

func CaptureUnitPortrait(p gamecore.Provider, owner, id int32) (gfc.UnitPortrait, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return gfc.UnitPortrait{}, err
	}
	if h.hasUnitScenes() {
		return capturePrivateLiveUnitPortrait(p, h, owner, id)
	}
	return captureUnitPortrait(p, h, C.X5_PORTRAIT_LIVE_UNIT, owner, id)
}

func (h *services) hasUnitScenes() bool {
	return h.privateScenes != nil && (h.privateScenes.full() || h.render.live)
}

func CaptureUnitTypePortrait(p gamecore.Provider, unit int32) (gfc.UnitPortrait, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return gfc.UnitPortrait{}, err
	}
	if h.hasUnitScenes() {

		return capturePrivateUnitTypePortrait(p, h, unit)
	}
	return captureUnitPortrait(p, h, C.X5_PORTRAIT_UNIT_TYPE, -1, unit)
}

func captureUnitPortrait(p gamecore.Provider, h *services, kind C.int, owner, id int32) (out gfc.UnitPortrait, err error) {
	var raw C.x5_unit_portrait
	var f C.x5_failure
	var ctx C.x5_portrait_context
	if C.x5_portrait_context_v1(p.Handle, p.Base, &ctx, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	artOwner := C.int32_t(owner)
	if kind == C.X5_PORTRAIT_UNIT_TYPE {

		artOwner = ctx.active
		if artOwner == -1 {
			artOwner = ctx.alternate
		}
	}
	if C.x5_unit_portrait_v1(p.Handle, p.Base, kind, artOwner, C.int32_t(id), &raw, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	if err = Check(p); err != nil {
		return
	}
	out.Owner, out.ID, out.Era, out.UnitType = owner, id, int32(raw.era), int32(raw.unit)
	if kind == C.X5_PORTRAIT_UNIT_TYPE {
		if out.Era == -1 {
			out.Era = 0
		}
		out.TypeOnly = true
		out.ID = -1
	}
	switch {
	case raw.land != 0:
		out.Mode = 0
	case raw.air != 0:
		out.Mode = 1
	case raw.sea != 0:
		out.Mode = 2
	case raw.domain_air != 0:
		out.Mode = 1
	case raw.domain_land == 0:
		return out, errors.New("unrecognized portrait domain")
	}
	out.Scale, out.InterfaceScale = float32(raw.scale), float32(raw.interface_scale)
	if out.Color, out.Primary, err = privatePalette(p, ctx); err != nil {
		return
	}
	var light *C.char
	if C.x5_plot_light_v1(p.Handle, p.Base, &light, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	for _, v := range []struct {
		src *C.char
		dst *string
	}{{raw.nif, &out.NIF}, {raw.shader, &out.ShaderNIF}, {raw.kfm, &out.KFM}, {light, &out.Light}} {
		*v.dst, err = h.codePage.Decode([]byte(C.GoString(v.src)))
		if err != nil {
			return
		}
	}
	return out, Check(p)
}

func privatePalette(p gamecore.Provider, ctx C.x5_portrait_context) (int32, [4]float32, error) {
	var f C.x5_failure

	var fromCiv C.int
	paletteOwner := C.int(ctx.active)
	if ctx.active == -1 {
		if ctx.civilizations <= 0 {
			return -1, [4]float32{}, errors.New("no civilizations for portrait palette")
		}
		var choice C.uint16_t
		if C.x5_async_draw_v1(p.Handle, p.Base, C.uint16_t(ctx.civilizations), &choice, &f) == 0 {
			return -1, [4]float32{}, errors.New(C.GoString(&f.text[0]))
		}
		paletteOwner = C.int(choice)
		fromCiv = 1
	}
	var primary C.int32_t
	if C.x5_portrait_primary_v1(p.Handle, p.Base, fromCiv, paletteOwner, &primary, &f) == 0 {
		return -1, [4]float32{}, errors.New(C.GoString(&f.text[0]))
	}
	rgb, err := InfoColor(p, int32(primary))
	return int32(primary), rgb, err
}

func CaptureModelGraphic(p gamecore.Provider) (out gfc.ModelGraphic, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return out, err
	}
	if out.Environment, err = InterfaceGraphic(p, "CIVILOPEDIA_SKY_ENVIRONMENT"); err != nil {
		return
	}
	if h.privateScenes.full() {
		return out, Check(p)
	}
	var ctx C.x5_portrait_context
	var f C.x5_failure
	if C.x5_portrait_context_v1(p.Handle, p.Base, &ctx, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	_, out.Primary, err = privatePalette(p, ctx)
	return
}

func CaptureBuildingPreview(p gamecore.Provider, id int32, background bool) (out gfc.ModelGraphic, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return out, err
	}
	var raw C.x5_building_portrait
	var f C.x5_failure
	var show C.int
	if background {
		show = 1
	}
	if C.x5_building_portrait_v1(p.Handle, p.Base, C.int32_t(id), show, &raw, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	b := &gfc.BuildingPreview{Type: id, Scale: float32(raw.scale), InterfaceScale: float32(raw.interface_scale)}
	for _, v := range []struct {
		raw *C.char
		dst *string
	}{{raw.nif, &b.NIF}, {raw.kfm, &b.KFM}, {raw.lsystem, &b.LSystem}} {
		if *v.dst, err = h.codePage.Decode([]byte(C.GoString(v.raw))); err != nil {
			return out, err
		}
	}
	def, err := h.cityDefinition(p)
	if err != nil {
		return out, err
	}
	b.NoRotate, err = def.FirstScalarBool("building:"+b.LSystem, "bNoRotateCivilopedia")
	if err != nil {
		return out, err
	}
	if background {
		b.Domain = 1
		tag := "CIVILOPEDIA_ANCIENT_BATTLEGROUND"
		if raw.water != 0 {
			b.Domain = 4
			tag = "CIVILOPEDIA_AMPHIB_ENVIRONMENT"
		}
		out.Environment, err = InterfaceGraphic(p, tag)
		if err != nil {
			return out, err
		}
	}
	out.Building = b
	if h.privateScenes != nil {
		return out, Check(p)
	}
	var ctx C.x5_portrait_context
	if C.x5_portrait_context_v1(p.Handle, p.Base, &ctx, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	_, out.Primary, err = privatePalette(p, ctx)
	return out, err
}

func CaptureInfoPreview(p gamecore.Provider, kind gfc.InfoGraphicKind, id int32, background bool) (out gfc.ModelGraphic, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return out, err
	}
	var catalog C.int
	switch kind {
	case gfc.InfoGraphicBonus:
		catalog = C.X5_INFO_BONUS
	case gfc.InfoGraphicImprovement:
		catalog = C.X5_INFO_IMPROVEMENT
	default:
		return out, errors.New("unknown Civilopedia info catalog")
	}
	var raw C.x5_info_portrait
	var f C.x5_failure
	if C.x5_info_portrait_v1(p.Handle, p.Base, catalog, C.int32_t(id), &raw, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	if err = Check(p); err != nil {
		return out, err
	}
	info := &gfc.InfoPreview{Kind: kind, Type: id, Show: gfc.WidgetShow(raw.show)}
	out.Info = info
	if info.Show == gfc.WidgetShowNone {
		return out, nil
	}
	if info.Show != gfc.WidgetShowLand && info.Show != gfc.WidgetShowWater {
		return out, errors.New("unknown SDK Civilopedia widget visibility")
	}
	info.Scale, info.InterfaceScale = float32(raw.scale), float32(raw.interface_scale)
	for _, v := range []struct {
		raw *C.char
		dst *string
	}{{raw.nif, &info.NIF}, {raw.kfm, &info.KFM}} {
		if *v.dst, err = h.codePage.Decode([]byte(C.GoString(v.raw))); err != nil {
			return out, err
		}
	}
	if background {
		tag := "CIVILOPEDIA_ANCIENT_BATTLEGROUND"
		if info.Show == gfc.WidgetShowWater {
			tag = "CIVILOPEDIA_WATER_ENVIRONMENT"
		}
		if out.Environment, err = InterfaceGraphic(p, tag); err != nil {
			return out, err
		}
	}
	if h.privateScenes.full() {
		return out, Check(p)
	}
	var ctx C.x5_portrait_context
	if C.x5_portrait_context_v1(p.Handle, p.Base, &ctx, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	if _, out.Primary, err = privatePalette(p, ctx); err != nil {
		return out, err
	}
	return out, Check(p)
}
