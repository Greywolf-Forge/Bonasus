//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "city_info.h"
#include "trigger.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/gametext"
	"errors"
	"math"
	"reflect"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

var errCityBarGFCFont = errors.New("negative CITY_BILLBOARDS scale requires GFC font owner")

type cityBarArt struct {
	fontSHA  string
	curves   map[string]presentation.DetailCurve
	bodies   map[uint64]*entityBinding
	plotSize float32
	font     *gametext.BitmapFont
	paths    map[string]string
	model    *nap.RestModel
	scale    float32
}

func (a *cityBarArt) path(p gamecore.Provider, h *services, tag string) (string, error) {
	if a.paths == nil {
		a.paths = make(map[string]string)
	}
	if name, ok := a.paths[tag]; ok {
		return name, nil
	}
	file, err := h.currentInterfaceArtPath(p, tag)
	if err != nil {
		return "", err
	}
	a.paths[tag] = file
	return file, nil
}

func (h *services) currentInterfaceArtPath(p gamecore.Provider, tag string) (string, error) {
	key := C.CString(tag)
	defer C.free(unsafe.Pointer(key))
	var name *C.char
	var f C.x5_failure
	if C.x5_interface_art_path(p.Handle, p.Base, key, &name, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	if e := Check(p); e != nil {
		return "", e
	}
	file, e := h.codePage.Decode([]byte(C.GoString(name)))
	if e != nil {
		return "", e
	}
	if file == "" {
		return "", errors.New("empty InterfaceArt path for " + tag)
	}
	return file, nil
}
func (a *cityBarArt) load(p gamecore.Provider, h *services) error {
	if a.model != nil {
		return nil
	}
	if a.scale < 0 {
		return errCityBarGFCFont
	}
	art, e := MiscEffect(p, "CITY_BILLBOARDS")
	if e != nil {
		return e
	}
	a.plotSize = art.PlotSize
	a.scale = art.Scale
	if a.scale < 0 {
		return errCityBarGFCFont
	}
	name, e := a.path(p, h, "INTERFACE_CITY_BAR_MODEL")
	if e != nil {
		return e
	}
	m, e := nap.LoadRestWithMarkers(h.catalog, name, presentation.CityMarkerNames())
	if e != nil {
		return e
	}
	if a.font == nil {
		bank, err := h.bitmapBank(p, "FONTS_GAMEFONT")
		if err != nil {
			return err
		}
		a.font, a.fontSHA = bank.Font, bank.SHA
	}
	a.curves, e = h.detailCurves(p, []string{"CITYBILLBOARD_ANGLE_SCALE", "CITYBILLBOARD_SCALE"})
	if e != nil {
		return e
	}
	a.model = m
	return nil
}
func detailFloat(p gamecore.Provider, name string) (float32, error) {
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	var n C.float
	var diag C.x5_failure
	if C.x5_detail_float(p.Handle, p.Base, key, &n, &diag) == 0 {
		return 0, errors.New(C.GoString(&diag.text[0]))
	}
	return float32(n), Check(p)
}
func copyCityMeter(v C.x5_city_meter, previous *presentation.CityMeter) (presentation.CityMeter, error) {
	n := int(v.colors)
	if n <= 0 || v.count > v.colors || n > (math.MaxUint16-4)/4 {
		return presentation.CityMeter{}, errors.New("native city meter counts disagree")
	}
	var next presentation.CityMeter
	next.Shown = v.show != 0
	if previous == nil {
		next.Palette = make([][4]float32, n)
		next.Fractions = make([]float32, n)
		for i, x := range unsafe.Slice(v.palette, n) {
			next.Palette[i] = [4]float32{float32(x.r), float32(x.g), float32(x.b), float32(x.a)}
			next.Fractions[i] = 1 / float32(n)
		}
	} else {
		if len(previous.Palette) != n {
			return presentation.CityMeter{}, errors.New("city meter changed SDK definition during its lifetime")
		}
		next.Palette = previous.Palette
		next.Fractions = slices.Clone(previous.Fractions)
	}
	if next.Shown {
		for i, x := range unsafe.Slice(v.fractions, int(v.count)) {
			next.Fractions[i] = float32(x)
		}
	}
	return next, nil
}
func (h *services) cityContent(p gamecore.Provider, body *CityBody, obj unsafe.Pointer) (*presentation.CityBillboard, error) {
	art := &h.entities.cityBar
	if e := art.load(p, h); e != nil {
		return nil, e
	}
	var v C.x5_city_content
	var f C.x5_failure
	if C.x5_city_content_read(p.Handle, p.Base, obj, &v, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_city_content_drop(v.storage)
	if e := Check(p); e != nil {
		return nil, e
	}
	out := presentation.CityBillboard{FontSHA: art.fontSHA, AngleScale: art.curves["CITYBILLBOARD_ANGLE_SCALE"], DistanceScale: art.curves["CITYBILLBOARD_SCALE"], Model: art.model.Source.Path, ModelSHA: art.model.SHA256, Scale: art.scale, Capital: v.capital != 0, Selectable: v.selectable != 0}
	style, err := h.engineSettings.CityBarStyle()
	if err != nil {
		return nil, err
	}
	out.ModelScale = style.Model
	for i, scale := range style.Text {
		v := art.model.Markers[i].Translation
		out.TextPosition[i] = [3]float32{v.X, v.Y, v.Z}
		out.TextScale[i] = scale
	}
	out.Selected = h.selectedCities.find(selectedObject{int32(body.Owner), int32(body.ID)}) != nil
	var e error
	for _, field := range []struct {
		v   C.x5_city_text
		dst *string
	}{{v.name, &out.Name}, {v.population, &out.Population}, {v.order, &out.Order}, {v.icons, &out.Icons}} {
		*field.dst, e = wideText(field.v.data, field.v.count)
		if e != nil {
			return nil, e
		}
	}
	color := func(v C.x5_bar_color) [4]float32 {
		return [4]float32{float32(v.r), float32(v.g), float32(v.b), float32(v.a)}
	}
	out.Dot, out.Ink, out.Background = color(v.dot), color(v.ink), color(v.background)
	out.ProductionIcon, e = h.codePage.Decode([]byte(C.GoString(v.production_icon)))
	if e != nil {
		return nil, e
	}
	var food, production *presentation.CityMeter
	if old := body.Billboard; old != nil {
		food, production = &old.Food, &old.Production
	}
	out.Food, e = copyCityMeter(v.food, food)
	if e != nil {
		return nil, e
	}
	out.Production, e = copyCityMeter(v.production, production)
	if e != nil {
		return nil, e
	}
	palette := "REGULAR"
	if out.Capital {
		palette = "CAPITAL"
	}
	out.Texture, e = art.path(p, h, "INTERFACE_CITY_BAR_"+palette+"_TEXTURE")
	if e != nil {
		return nil, e
	}
	out.Glow, e = art.path(p, h, "INTERFACE_CITY_BAR_"+palette+"_GLOW")
	if e != nil {
		return nil, e
	}
	if v.production_icon != nil {
		out.IconBevel, e = art.path(p, h, "INTERFACE_CITY_BAR_PRODUCTION_ICON_BEVEL")
		if e != nil {
			return nil, e
		}
		out.IconMask, e = art.path(p, h, "INTERFACE_CITY_BAR_PRODUCTION_ICON_MASK")
		if e != nil {
			return nil, e
		}
	}
	for i, text := range []string{out.Name, out.Population, out.Order, out.Icons} {
		if i == 0 || i == 2 {
			text, e = gametext.PlainBitmapText(text)
			if e != nil {
				return nil, e
			}
		}
		out.Text[i], e = art.font.Centered(text)
		if e != nil {
			return nil, e
		}
	}
	return &out, nil
}

func (h *services) updateCityInfo(p gamecore.Provider, b *entityBinding, holder, sdk unsafe.Pointer, effectsOnly bool) error {
	previous := b.CityBody
	content := previous.Billboard
	var fontIssue error
	if !effectsOnly {
		var err error
		content, err = h.cityContent(p, previous, sdk)
		if h.entities.byHolder[holder] != b || b.CityBody != previous {
			return errors.New("SDK city body retired during its billboard update")
		}
		if errors.Is(err, errCityBarGFCFont) {
			fontIssue = err
			content = previous.Billboard
		} else if err != nil {
			return err
		}
	}
	var effects presentation.CityEffects
	if e := h.cityVisibleEffects(p, sdk, &effects); e != nil {
		return e
	}
	if h.entities.byHolder[holder] != b || b.CityBody != previous {
		return errors.New("SDK city body retired during its effects update")
	}
	if effects.NeedsCRT {

		effects.Names = previous.Effects.Names
		effects.Models = previous.Effects.Models
	}
	if h.entities.cityBar.bodies == nil {
		h.entities.cityBar.bodies = make(map[uint64]*entityBinding)
	}
	h.entities.cityBar.bodies[b.Serial] = b
	b.cityFontPending = false
	billChanged := !reflect.DeepEqual(content, previous.Billboard)
	fxChanged := !effects.SameDemand(previous.Effects)
	if billChanged || fxChanged {
		body := *previous
		h.entities.visualRevision++
		if billChanged {
			body.Billboard = content
		}
		if fxChanged {
			effects.Revision = h.entities.visualRevision
			body.Effects = effects
		}
		b.CityBody = &body
	}
	return fontIssue
}

func (h *services) cityVisibleEffects(p gamecore.Provider, obj unsafe.Pointer, out *presentation.CityEffects) error {
	if h.entities.hideCityFX {
		return nil
	}
	var err error
	value := func(op C.int) bool {
		if err != nil {
			return false
		}
		var n C.int
		var f C.x5_failure
		if C.x5_city_effect_value(p.Handle, p.Base, obj, op, &n, &f) == 0 {
			err = errors.New(C.GoString(&f.text[0]))
		} else {
			err = Check(p)
		}
		return n != 0
	}
	if value(C.X5_CITY_EFFECTS_OPTION) {
		return err
	}
	var crtToken C.uintptr_t
	if value(C.X5_CITY_WLTKD) && !(value(C.X5_CITY_OCCUPIED) && value(C.X5_CITY_VISIBLE_TO_OWNER)) && (value(C.X5_CITY_OBSERVER_TEAM) || value(C.X5_CITY_DEBUG)) {
		live := activeClient.Load()
		if live == nil || live.host != h || live.provider != p {
			return errors.New("city effect query lost the active provider")
		}
		if !live.hasGraphicsCRT() {
			out.NeedsCRT = true
			return err
		}
		crtToken = C.uintptr_t(live.token)
	}
	if err != nil {
		return err
	}
	var rows C.x5_city_effect_rows
	var f C.x5_failure
	if C.x5_city_effects(p.Handle, p.Base, obj, crtToken, &rows, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_city_effects_drop(rows.storage)
	if err = Check(p); err != nil {
		return err
	}
	out.Queried = true
	for _, ptr := range unsafe.Slice(rows.names, int(rows.count)) {
		if ptr == nil {
			return errors.New("SDK city effect has no name")
		}
		name, e := h.codePage.Decode([]byte(C.GoString(ptr)))
		if e != nil {
			return e
		}
		model, e := h.cityEffectModel(p, ptr, name)
		if e != nil {
			return e
		}
		out.Names = append(out.Names, name)
		out.Models = append(out.Models, model)
	}
	return nil
}

func (h *services) cityEffectModel(p gamecore.Provider, raw *C.char, name string) (presentation.EffectModel, error) {
	r := &h.entities
	if m, ok := r.effectInfo[name]; ok {
		return m, nil
	}
	var info C.x5_effect_info
	var f C.x5_failure
	if C.x5_named_effect_info(p.Handle, p.Base, raw, &info, &f) == 0 {
		return presentation.EffectModel{}, errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return presentation.EffectModel{}, err
	}
	m := presentation.EffectModel{ID: -1, Type: name}
	switch {
	case info.valid == 0:
		m.Issue = "name does not identify an entry in the active CvEffectInfo table"
	case info.path == nil:
		m.Issue = "selected CvEffectInfo has no model path"
	default:
		path, e := h.codePage.Decode([]byte(C.GoString(info.path)))
		if e != nil {
			return presentation.EffectModel{}, e
		}
		m.ID, m.Path, m.Scale, m.UpdateRate, m.Projectile = int(info.id), path, float32(info.scale), float32(info.update_rate), info.projectile != 0
		if path == "" {
			m.Issue = "selected CvEffectInfo has an empty model path"
		} else {
			if r.effectAssets == nil {
				r.effectAssets = presentation.NewEffectAssets(h.catalog)
			}
			m.Asset = r.effectAssets.Get(path)
		}
	}
	if r.effectInfo == nil {
		r.effectInfo = make(map[string]presentation.EffectModel)
	}
	r.effectInfo[name] = m
	return m, nil
}

func WorldCityBillboards(p gamecore.Provider, view *presentation.Visibility) ([]presentation.WorldCity, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if view == nil {
		return nil, errors.New("city view has no active perspective")
	}
	r := &h.entities.cityBar
	if len(r.bodies) == 0 {
		return nil, nil
	}
	var order []uint64
	for serial, b := range r.bodies {
		if !b.Removed && b.CityBody != nil {
			order = append(order, serial)
		}
	}
	if len(order) == 0 {
		return nil, nil
	}
	slices.Sort(order)
	cities := make([]C.uintptr_t, len(order))
	revealed := make([]C.uchar, len(order))
	for i, s := range order {
		cities[i] = C.uintptr_t(r.bodies[s].sdk)
	}
	_, team := view.Perspective()
	var f C.x5_failure
	if C.x5_city_reveals(p.Handle, p.Base, C.int(team), &cities[0], &revealed[0], C.size_t(len(order)), &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if e = Check(p); e != nil {
		return nil, e
	}
	var out []presentation.WorldCity
	showBillboard := !h.cityScreen && !h.bareMapMode() && !h.transport.combatFocus
	radius, e := plotSizedProxyRadius(p, r.plotSize)
	if e != nil {
		return nil, e
	}
	for i, s := range order {
		if revealed[i] == 0 {
			continue
		}
		binding := r.bodies[s]
		b := binding.CityBody
		row := presentation.WorldCity{Layout: r.bodies[s].cityLayout, LayoutOrder: r.bodies[s].cityLayoutOrder, ShowBillboard: showBillboard && b.Billboard != nil, ProxyRadius: radius, Serial: s, X: b.X, Y: b.Y, PlotSize: r.plotSize, Origin: b.Origin, Billboard: binding.cityBillboard.capture(b.Billboard), Effects: b.Effects, Model: r.model}
		if row.Billboard != nil {
			row.BillboardOrigin, e = h.cityBillboardOrigin(b.Origin)
			if e != nil {
				return nil, e
			}
		}
		if r.font != nil {
			row.Font = r.font.Atlas
		}
		out = append(out, row)
	}
	return out, nil
}
