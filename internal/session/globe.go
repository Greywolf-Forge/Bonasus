//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "globe.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/atomicfile"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/userprofile"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime/cgo"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func ReadGlobeLayers(p gamecore.Provider) ([]GlobeLayer, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if h.globeLayers != nil {
		return slices.Clone(h.globeLayers.rows), nil
	}
	var layers []GlobeLayer
	sink := cgo.NewHandle(&layers)
	defer sink.Delete()
	var failure C.x5_failure
	if C.x5_globe_layers_v1(p.Handle, p.Base, C.uintptr_t(sink), &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return nil, err
	}
	layers = append(layers, GlobeLayer{SDKType: -1, Options: 5, Name: "STRATEGY", Help: "TXT_KEY_GLOBELAYER_STRATEGY", Style: "Button_HUDGlobeStrategy_Style", GlobeRequired: true})

	h.globeLayers = &globeLayerState{current: -1, rows: layers, options: make([]int, len(layers)), lines: &h.lines}
	return slices.Clone(layers), nil
}

//export x5_globe_layer
func x5_globe_layer(token C.uintptr_t, kind, options C.int, name, help, style *C.char, globe, cities C.int) {
	layers := cgo.Handle(token).Value().(*[]GlobeLayer)
	*layers = append(*layers, GlobeLayer{SDKType: int(kind), Options: int(options), Name: C.GoString(name), Help: C.GoString(help), Style: C.GoString(style), GlobeRequired: globe != 0, ZoomCities: cities != 0})
}

func BindMapProfile(p gamecore.Provider, profile *userprofile.Profile) error {
	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.mapProfile = profile
	return nil
}

func FrozenWorldBackground(p gamecore.Provider) (presentation.FrozenBackground, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return presentation.FrozenBackground{}, err
	}
	if h.mapProfile == nil || h.mapProfile.Movie != 0 || h.catalog.HideMovieBackground() {
		return presentation.FrozenBackground{}, nil
	}
	return presentation.FrozenBackground{Enabled: true, GlobeQuality: h.mapProfile.Globe}, nil
}

func displayPublication(err error) error {
	if errors.Is(err, atomicfile.ErrPublishedSync) {
		fmt.Fprintln(os.Stderr, "Profile durability warning:", err)
		return nil
	}
	return err
}

func (h *services) saveMapProfile(layer, option int32) error {
	profile := h.mapProfile
	if profile == nil {
		return nil
	}
	oldLayer, oldOption := profile.GlobeLayer, profile.GlobeOption
	profile.GlobeLayer, profile.GlobeOption = layer, option
	if profile.Selection != nil {
		if err := displayPublication(profile.SaveSelected(profile.Name)); err != nil {
			profile.GlobeLayer, profile.GlobeOption = oldLayer, oldOption
			return err
		}
	}
	return nil
}
func (h *services) selectMapLayer(p gamecore.Provider, ordinal int, write bool) error {
	state := h.globeLayers
	if ordinal == int(state.current) {
		return nil
	}
	var next *presentation.PlotIndicators
	if ordinal >= 0 {
		if ordinal >= len(state.rows) {
			return errors.New("layer outside SDK registry")
		}
		row := state.rows[ordinal]
		var err error
		next, err = h.readPlotIndicators(p, row, state.options[ordinal])
		if err != nil {
			return err
		}
	}

	if state.armed {
		if err := h.leaveGlobeLayer(p, state.current); err != nil {
			return err
		}
	}
	if write && h.mapProfile != nil {
		if err := h.saveMapProfile(int32(ordinal), h.mapProfile.GlobeOption); err != nil {
			return err
		}
	}
	state.current, state.indicators = int32(ordinal), next
	h.setDirty(2, false)
	h.setDirty(3, true)
	return nil
}

func (h *services) ordinaryLayer(p gamecore.Provider, name string, option, mode int) error {
	rows, err := ReadGlobeLayers(p)
	if err != nil {
		return err
	}
	state := h.globeLayers
	if mode == 0 {
		return h.selectMapLayer(p, -1, true)
	}
	id := slices.IndexFunc(rows, func(row GlobeLayer) bool { return row.Name == name })
	if id < 0 || option < 0 || rows[id].Options <= option {
		return errors.New("missing SDK map layer or option: " + name)
	}
	if mode < 0 {
		if err := h.saveMapProfile(state.current, int32(option)); err != nil {
			return err
		}
		state.options[id] = option
		if int(state.current) == id {
			id = -1
		}
	}
	return h.selectMapLayer(p, id, true)
}

//export x5_toggle_globe
func x5_toggle_globe(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}

	if h.mainCamera != nil || h.mainCameraPending != nil || h.mainCameraFailure != nil {
		if err := h.toggleMainCameraGlobe(activeClient.Load().provider); err != nil {
			h.fail(err)
			return 0
		}
		return 1
	}
	if view, ok := h.viewport.Read(); ok && view.HasCamera && view.CanToggleGlobe {
		focused, err := InterfaceFocused(activeClient.Load().provider)
		if err != nil {
			h.fail(err)
			return 0
		}
		if !focused {
			target := h.globeReturnZoom
			if view.GlobePhase == presentation.GlobeNear {
				h.globeReturnZoom = view.Zoom
				target = 1
			}
			h.viewport.RequestZoom(target)
		}
	}
	return 1
}

//export x5_globe_up
func x5_globe_up(token C.uintptr_t) C.int {
	if h := mapOwner(token); h != nil {
		v, _ := h.viewport.Read()
		return truth(v.GlobeUp())
	}
	return 0
}

//export x5_map_resources
func x5_map_resources(token C.uintptr_t, mode C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if err := h.ordinaryLayer(activeClient.Load().provider, "RESOURCES", 0, int(mode)); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

//export x5_map_unit_layer
func x5_map_unit_layer(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if err := h.ordinaryLayer(activeClient.Load().provider, "UNITS", 2, -1); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

func (h *services) restoreMapLayer(p gamecore.Provider) error {
	profile := h.mapProfile
	if profile == nil || profile.GlobeLayer < 0 {
		return nil
	}
	rows, err := ReadGlobeLayers(p)
	if err != nil {
		return err
	}
	id, option := int(profile.GlobeLayer), int(profile.GlobeOption)
	if !availableMapLayer(rows, id, option) {
		fmt.Fprintf(os.Stderr, "Skipping unavailable profile map layer %d option %d for the current SDK registry\n", id, option)
		return nil
	}
	if rows[id].Options > 0 {
		h.globeLayers.options[id] = option
	}
	return h.selectMapLayer(p, id, false)
}

type indicatorSink struct {
	host   *services
	result *presentation.PlotIndicators
	err    error
}

func (h *services) readPlotIndicators(p gamecore.Provider, row GlobeLayer, option int) (*presentation.PlotIndicators, error) {
	return h.copyPlotIndicators(p, row, option, nil)
}
func (h *services) copyPlotIndicators(p gamecore.Provider, row GlobeLayer, option int, owner *C.x5_globe_layer_owner) (*presentation.PlotIndicators, error) {
	v := &presentation.PlotIndicators{Name: row.Name, Option: option}

	if row.SDKType < 0 {
		return v, nil
	}
	sink := indicatorSink{host: h, result: v}
	token := cgo.NewHandle(&sink)
	defer token.Delete()
	var size C.float
	var f C.x5_failure
	var ok C.int
	if owner != nil {
		ok = C.x5_globe_result_indicators_v1(p.Handle, p.Base, owner, C.uintptr_t(token), &size, &f)
	} else {
		ok = C.x5_globe_indicators_v1(p.Handle, p.Base, C.int(row.SDKType), C.int(option), C.uintptr_t(token), &size, &f)
	}
	if ok == 0 {
		return nil, errors.Join(sink.err, errors.New(C.GoString(&f.text[0])))
	}
	if err := Check(p); err != nil {
		return nil, err
	}
	v.PlotSize = float32(size)
	if !(v.PlotSize > 0) {
		return nil, errors.New("invalid plot indicator landscape scale")
	}
	return v, readIndicatorArt(p, v)
}

func readIndicatorArt(p gamecore.Provider, v *presentation.PlotIndicators) error {
	for _, r := range []struct {
		tag string
		dst *string
	}{{"INTERFACE_PLOTPICKER_ARROW", &v.Arrow}, {"INTERFACE_PLOTPICKER_OVERLAY", &v.Overlay}, {"INTERFACE_PLOTPICKER_ALPHAOVERLAY", &v.Mask}} {
		path, err := InterfaceGraphic(p, r.tag)
		if err != nil {
			return err
		}
		*r.dst = path
	}
	return nil
}

//export x5_globe_colors
func x5_globe_colors(token C.uintptr_t, data *C.float, count C.size_t) C.int {
	sink := cgo.Handle(token).Value().(*indicatorSink)
	if uint64(count) > uint64(math.MaxInt)/16 {
		sink.err = errors.New("globe texture exceeds address space")
		return 0
	}
	sink.result.Colors = slices.Clone(unsafe.Slice((*[4]float32)(unsafe.Pointer(data)), int(count)))
	return 1
}

//export x5_globe_indicator
func x5_globe_indicator(token C.uintptr_t, x, y, r, g, b C.float, visibility C.int, icon *C.char, help *C.x5_wide, count C.size_t) C.int {
	sink := cgo.Handle(token).Value().(*indicatorSink)
	var item presentation.PlotIndicator
	item.Visibility = presentation.IndicatorVisibility(visibility)
	item.Point = [2]float32{float32(x), float32(y)}
	item.Color = [3]float32{float32(r), float32(g), float32(b)}
	for _, v := range []C.float{x, y, r, g, b} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			sink.err = errors.New("invalid SDK plot indicator")
			return 0
		}
	}
	item.Icon, sink.err = sink.host.codePage.Decode([]byte(C.GoString(icon)))
	if sink.err == nil {
		item.Help, sink.err = wideText(help, count)
	}
	if sink.err != nil {
		return 0
	}
	sink.result.Items = append(sink.result.Items, item)
	return 1
}

func (h *services) invalidateUnitIndicators() error {
	state := h.globeLayers
	if state == nil || state.current < 0 {
		return nil
	}
	row, err := state.row(state.current)
	if err != nil {
		return err
	}
	const unitLayer = 1
	if row.SDKType == unitLayer {
		h.setDirty(2, true)
	}
	return nil
}

func UpdateMapIndicators(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	state := h.globeLayers
	if state == nil || !h.interfaceBits[2] {
		return nil
	}
	if state.current >= 0 {
		next, err := h.readPlotIndicators(p, state.rows[state.current], state.options[state.current])
		if err != nil {
			return err
		}
		if old := state.indicators; old == nil || old.Name != next.Name || old.Option != next.Option || old.PlotSize != next.PlotSize || old.Arrow != next.Arrow || old.Overlay != next.Overlay || old.Mask != next.Mask || !slices.Equal(old.Items, next.Items) || !slices.Equal(old.Colors, next.Colors) {
			state.indicators = next
		}
	}
	h.setDirty(2, false)
	return nil
}

type indicatorLayout struct {
	size        presentation.IndicatorSize
	base, sized *presentation.PlotIndicators
}

func (l *indicatorLayout) resize(on, off float32) bool {
	if !(on > 0 && on <= math.MaxFloat32 && off >= 0 && off <= math.MaxFloat32) {
		return false
	}
	l.size = presentation.IndicatorSize{OnScreen: on, OffScreen: off}
	return true
}

//export x5_plot_indicator_size
func x5_plot_indicator_size(token C.uintptr_t, on, off C.float) C.int {
	h := mapOwner(token)
	if h == nil || !h.indicatorLayout.resize(float32(on), float32(off)) {
		return 0
	}
	return 1
}

func (l *indicatorLayout) view(base *presentation.PlotIndicators) *presentation.PlotIndicators {
	if base == nil || l.size == base.Size {
		l.base, l.sized = nil, nil
		return base
	}
	if l.base != base || l.sized.Size != l.size {
		copy := *base
		copy.Size = l.size
		l.base, l.sized = base, &copy
	}
	return l.sized
}

func MapIndicators(p gamecore.Provider, messages *HUDLines) (*presentation.PlotIndicators, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	base, err := h.layerIndicators()
	if err != nil {
		return nil, err
	}
	base, err = h.lines.overlay(base, func() (int32, error) { return h.strategyPlayer(p) }, func(owner int32) ([4]float32, error) {
		return primaryPlayerColor(p, owner)
	})
	if err != nil {
		return nil, err
	}
	if messages != nil {
		base = messages.WithIndicators(base)
	}
	return h.indicatorLayout.view(base), nil
}

func (h *services) layerIndicators() (*presentation.PlotIndicators, error) {
	if h.globeLayers == nil {
		return nil, nil
	}
	if i := h.globeLayers.current; i >= 0 {
		row, e := h.globeLayers.row(i)
		if e != nil {
			return nil, e
		}
		if row.GlobeRequired {
			v, _ := h.viewport.Read()
			if !v.GlobeUp() {
				return nil, nil
			}
		}
		if row.SDKType < 0 && h.globeLayers.indicators == nil {
			h.globeLayers.indicators = &presentation.PlotIndicators{Name: row.Name, Option: h.globeLayers.options[i]}
		}
	}
	return h.globeLayers.indicators, nil
}

func (h *services) checkGlobeLayerSDKOwner(p gamecore.Provider) error {
	owner, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if owner != h {
		return errors.New("Globe layer read has a foreign Engine owner")
	}
	return nil
}

func (h *services) currentGlobeLayerData(p gamecore.Provider, layer, option int32) (sdkGlobeLayerData, error) {
	if err := h.checkGlobeLayerSDKOwner(p); err != nil {
		return sdkGlobeLayerData{}, err
	}
	var raw C.x5_globe_layer_result
	var failure C.x5_failure
	ok := C.x5_globe_layer_result_v1(p.Handle, p.Base, C.int(layer), C.int(option), &raw, &failure)
	var err error
	if ok == 0 {
		err = errors.Join(Check(p), errors.New(C.GoString(&failure.text[0])))
	} else {
		err = Check(p)
	}
	return takeGlobeLayerResult(raw, h.tid, err)
}

func (h *services) currentGlobeNumPlots(p gamecore.Provider) (int32, error) {
	if err := h.checkGlobeLayerSDKOwner(p); err != nil {
		return 0, err
	}
	var value C.int
	var failure C.x5_failure
	if C.x5_globe_num_plots_v1(p.Handle, p.Base, &value, &failure) == 0 {
		return int32(value), errors.Join(Check(p), errors.New(C.GoString(&failure.text[0])))
	}
	return int32(value), Check(p)
}

func (h *services) currentGlobePlotXY(p gamecore.Provider, index uint32) (int32, int32, error) {
	if err := h.checkGlobeLayerSDKOwner(p); err != nil {
		return 0, 0, err
	}
	var x, y C.int
	var failure C.x5_failure
	if C.x5_globe_plot_xy_v1(p.Handle, p.Base, C.int(int32(index)), &x, &y, &failure) == 0 {
		return int32(x), int32(y), errors.Join(Check(p), errors.New(C.GoString(&failure.text[0])))
	}
	return int32(x), int32(y), Check(p)
}

const (
	widgetGlobeLayer  = 0xa0
	widgetGlobeOption = 0xa1
)

func (h *services) globeWidget(p gamecore.Provider, kind, value int32) error {
	rows, err := ReadGlobeLayers(p)
	if err != nil {
		return err
	}
	state := h.globeLayers
	old := state.current
	next := value
	if kind == widgetGlobeOption {
		next = old
		if next < 0 || int(next) >= len(rows) || value < 0 || int(value) >= rows[next].Options {
			return nil
		}
		if rows[next].SDKType < 0 && value == strategyDeleteLines {
			player, err := h.strategyPlayer(p)
			if err != nil {
				return err
			}
			h.lines.erase(player)
		}
		if state.options[next] == int(value) && !state.reselectSign(rows[next], int(value), h.pointer.mode) {
			return nil
		}
	} else if next == old {
		next = -1
	}
	if next < -1 || int(next) >= len(rows) {
		return nil
	}
	if old >= 0 {
		if err := h.leaveGlobeLayer(p, old); err != nil {
			return err
		}
	}
	state.current = next
	state.indicators = nil
	var option int32
	if next >= 0 {
		if kind == widgetGlobeOption {
			state.options[next] = int(value)
		}
		option = int32(state.options[next])
		if err := h.enterGlobeLayer(p, next); err != nil {
			return err
		}
	}
	h.setDirty(3, true)
	return h.saveMapProfile(next, option)
}
