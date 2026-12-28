//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"encoding/binary"
	"errors"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
)

func (w *Window) SetEngineSettings(s *presentation.EngineSettings) error {
	serial := s.Serial()
	if s == w.engine && serial == w.samplingSerial {
		return nil
	}
	sampling, err := s.TextureSampling()
	if err != nil {
		return err
	}
	if sampling != w.sampling {
		if w.native == nil {
			return errors.New("sampling update without a live renderer")
		}

		var params [12]C.float
		params[0] = C.float(sampling.WorldBias)
		params[1] = C.float(sampling.UIBias)
		params[2] = C.float(sampling.Anisotropy)
		if sampling.SharpenDetail {
			params[3] = 1
		}
		for i := range 4 {
			params[i+4] = C.float(binary.LittleEndian.Uint16(sampling.DetailMarker[i*2:]))
		}
		params[8], params[9] = C.float(sampling.PreviewTarget[0]), C.float(sampling.PreviewTarget[1])
		var failure C.x5_win_error
		if C.x5_texture_sampling(w.native, &params[0], &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}
	w.engine, w.samplingSerial, w.sampling = s, serial, sampling
	return nil
}

func (w *Window) setupPanel(width, height int32) gfc.Rect {
	if n, ok := w.engine.Numbers("SetupScreenSize", 2); ok && min(n[0], n[1]) >= 1 && max(n[0], n[1]) <= math.MaxInt16 {
		return gfc.SetupPanel([2]int32{int32(n[0]), int32(n[1])}, width, height)
	}
	return gfc.MapSelectorPanel(width, height)
}

func (w *Window) worldPreviewSize() (width, height int32) {
	if n, ok := w.engine.Numbers("WorldPickerScale", 2); ok && min(n[0], n[1]) >= 1 && max(n[0], n[1]) <= 1<<12 {
		return int32(worldPreviewWidth * int(n[0]) / 256), int32(worldPreviewHeight * int(n[1]) / 256)
	}
	return worldPreviewWidth, worldPreviewHeight
}

func (w *Window) plotHelpWidth(authored int32) int32 {
	const retail = 29
	characters := w.engine.Int("PlotHelpWidth", retail)
	if authored <= 0 || characters < 1 || characters > 127 {
		return authored
	}
	return int32(int64(authored) * int64(characters) / retail)
}
