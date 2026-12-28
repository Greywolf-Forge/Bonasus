//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "relief.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"unsafe"
)

func BindWindowLandscape(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if h.landscape != nil || h.windowLandscapeUnavailable != "" {
		return nil
	}
	if h.cold != nil && (!h.cold.python || h.mapScript == nil) {
		return errors.New("restored landscape requires the completed map, players and Python load")
	}
	var v C.x5_relief_map
	var f C.x5_failure
	if C.x5_relief_observe(p.Handle, p.Base, &v, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	defer func() {
		if v.owner != nil {
			C.x5_relief_drop(v.owner)
		}
	}()
	if err := Check(p); err != nil {
		return err
	}
	if v.random == 0 || C.GoString(v.height_file) != "" {
		h.windowLandscapeUnavailable = "active landscape requests authored height data"
		return nil
	}
	if v.cell_x != 17 || v.cell_y != 17 {
		return fmt.Errorf("unsupported procedural height tile layout %dx%d", v.cell_x, v.cell_y)
	}
	step := 2
	i := int(v.hires_option)
	if i < 0 || i >= len(h.graphicsPreferences) {
		return errors.New("SDK terrain detail option unavailable")
	}
	if h.graphicsPreferences[i] {
		if h.graphicsLevel == nil {
			return errors.New("high resolution landscape requires an active graphics level")
		}
		if *h.graphicsLevel == 0 {
			step = 1
		}
	}
	m := terrain.HeightMap{Width: int(v.width), Height: int(v.height), WrapX: v.wrap_x != 0, WrapY: v.wrap_y != 0, PlotSize: float32(v.plot_size), ZScale: float32(v.z_scale), HillScale: float32(v.hill_scale), PeakScale: float32(v.peak_scale), WaterHeight: int(v.water), SampleStep: step}
	waterScale := float32(v.water_z_scale)
	m.WaterZScale = &waterScale
	m.Sunlight, err = h.codePage.Decode([]byte(C.GoString(v.sun_file)))
	if err != nil {
		return err
	}
	for _, t := range unsafe.Slice(v.plots, int(v.nplots)) {
		m.Plots = append(m.Plots, terrain.HeightPlot{Kind: int(t.kind), Water: t.water != 0, NorthRiver: t.north != 0, WestRiver: t.west != 0, DirectionWE: int(t.direction_we), DirectionNS: int(t.direction_ns)})
	}
	for _, r := range unsafe.Slice(v.models, int(v.nmodels)) {
		file, e := h.codePage.Decode([]byte(C.GoString(r.file)))
		if e != nil {
			return e
		}
		rawBorder := C.GoString(r.border)
		border, e := h.codePage.Decode([]byte(rawBorder))
		if e != nil {
			return e
		}
		if rawBorder == border {
			rawBorder = ""
		}
		m.Rivers = append(m.Rivers, terrain.RiverModel{File: file, Border: border, BorderPacked: rawBorder, Connections: C.GoString(r.connect), Rotations: C.GoString(r.rotate), Delta: C.GoString(r.delta), Texture: int(r.texture)})
	}
	C.x5_relief_drop(v.owner)
	v.owner = nil
	sources, err := terrain.LoadHeightSources(h.catalog)
	if err != nil {
		return err
	}
	height, err := terrain.BuildRelief(m, sources)
	if err != nil {
		return err
	}
	h.landscape = height
	return nil
}

func WithWindowLandscape(p gamecore.Provider, run func() error) error {
	if run == nil {
		return errors.New("missing world scene callback")
	}
	if err := BindWindowLandscape(p); err != nil {
		return err
	}
	return run()
}
