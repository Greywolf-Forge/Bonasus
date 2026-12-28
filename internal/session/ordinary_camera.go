//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "camera.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
)

func OrdinaryCamera(p gamecore.Provider, surface *terrain.Surface) (presentation.OrdinaryLens, presentation.CameraMap, error) {
	h, err := postMenuOwner(p)
	var lens presentation.OrdinaryLens
	var m presentation.CameraMap
	if err != nil {
		return lens, m, err
	}
	fog := surface.Fog()
	_, team := fog.Perspective()
	m.Width, m.Height = fog.Size().X, fog.Size().Y
	m.WrapX, m.WrapY = fog.Wrapping()
	if relief, _ := surface.LightingSource(); relief != nil {
		_, m.RasterHeight = relief.Dimensions()
	}
	m.GraphicsLevel = -1
	if h.graphicsLevel != nil {
		m.GraphicsLevel = int(*h.graphicsLevel)
	}
	var native C.x5_camera_map_settings
	var failure C.x5_failure
	if C.x5_camera_map_v1(p.Handle, p.Base, C.int(team), &native, &failure) == 0 {
		return lens, m, errors.New(C.GoString(&failure.text[0]))
	}
	if err = Check(p); err != nil {
		return lens, m, err
	}
	m.Round = native.round != 0
	if h.ordinaryLens == nil {
		for _, field := range []struct {
			name  string
			value *float64
		}{
			{"CAMERA_MIN_DISTANCE", &lens.Minimum}, {"CAMERA_SMALLEST_MAX_DISTANCE", &lens.SmallestMaximum},
			{"CAMERA_MIN_SCROLL_SPEED", &lens.MinScrollSpeed}, {"CAMERA_MAX_SCROLL_SPEED", &lens.MaxScrollSpeed},
			{"CAMERA_START_DISTANCE", &lens.Start}, {"FIELD_OF_VIEW", &lens.FieldOfView},
			{"CAMERA_FAR_CLIP_Z_HEIGHT", &lens.FarClipHeight}, {"CAMERA_NEAR_FAR_PLANE_RATIO", &lens.NearFarRatio},
			{"CAMERA_LOWER_PITCH", &lens.LowerPitch}, {"CAMERA_UPPER_PITCH", &lens.UpperPitch},
			{"CAMERA_MIN_YAW", &lens.MinYaw}, {"CAMERA_MAX_YAW", &lens.MaxYaw}, {"CAMERA_MAX_TURN_OFFSET", &lens.MaxTurn},
		} {
			n, e := detailFloat(p, field.name)
			if e != nil {
				return lens, m, e
			}
			*field.value = float64(n)
		}
		curves, e := presentation.ReadCameraDetailFaders(h.catalog, h.codePage)
		if e != nil {
			return lens, m, e
		}
		if sky := curves["DF_SKY"].Keys; len(sky) > 0 {
			lens.SkyFirst = sky[0].At
		}
		if morph := curves["DF_GLOBE_MORPH"].Keys; len(morph) > 0 {
			lens.MorphFirst = morph[0].At
		}

		globeFader, e := h.unitFrame.detailManager.acceptSource("DF_GLOBE_TERRAIN", curves["DF_GLOBE_TERRAIN"])
		if e != nil {
			return lens, m, e
		}
		globe, e := globeFader.keysNow()
		if e != nil {
			return lens, m, e
		}
		maximumFader, e := h.unitFrame.detailManager.acceptSource("CAMERA_MAX_DISTANCE_FADER", curves["CAMERA_MAX_DISTANCE_FADER"])
		if e != nil {
			return lens, m, e
		}
		maximum, e := maximumFader.keysNow()
		if e != nil {
			return lens, m, e
		}
		lens.GlobeFirst, lens.GlobeLast = float64(globe[0].At), float64(globe[len(globe)-1].At)
		lens.MaximumFader = float64(maximum.At(0))
		lens.Overlays, err = h.cameraOverlaySources(p)
		if err != nil {
			return lens, m, err
		}
		h.ordinaryLens = &lens
	}
	result := *h.ordinaryLens
	result.WindowScroll = h.catalog.WindowMouseScrolling()
	if f := h.catalog.CameraFieldOfView(); f > 0 {
		result.FieldOfView = float64(f)
	}
	result.PlotSize = float64(native.plot_size)
	result.ForceSmallest = native.force_smallest != 0
	return result, m, nil
}

func (h *services) cameraOverlaySources(p gamecore.Provider) (*presentation.CameraOverlays, error) {
	var row C.x5_camera_overlay
	var failure C.x5_failure
	read := func(index int) error {
		if C.x5_camera_overlay_v1(p.Handle, p.Base, C.int(index), &row, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		return Check(p)
	}
	if err := read(-1); err != nil {
		return nil, err
	}
	count := int(row.count)
	if count < 0 {
		return nil, errors.New("negative SDK camera overlay count")
	}
	layers := make([]presentation.CameraOverlay, 0)
	for i := 0; i < count; i++ {
		if err := read(i); err != nil {
			return nil, err
		}
		if row.visible == 0 {
			continue
		}

		if row.texture == nil {
			return nil, errors.New("invalid active SDK camera overlay")
		}
		path, err := h.codePage.Decode([]byte(C.GoString(row.texture)))
		if err != nil {
			return nil, err
		}
		if path == "" {
			return nil, errors.New("empty active SDK camera overlay texture")
		}
		layers = append(layers, presentation.CameraOverlay{Index: i, Texture: path, Additive: row.blend == 1})
	}
	if len(layers) == 0 {
		return nil, nil
	}
	return &presentation.CameraOverlays{Layers: layers}, nil
}
