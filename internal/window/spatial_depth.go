// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/nap"
)

func spatialDepthVariants(mode string) [4]string {
	return [4]string{
		mode + ",depth_test_disabled,depth_draw_never",
		mode + ",depth_draw_never",
		mode + ",depth_test_disabled,depth_draw_always",
		mode + ",depth_draw_always",
	}
}

var spatialDepthModes = map[string][4]string{
	"cull_front":    spatialDepthVariants("cull_front"),
	"cull_back":     spatialDepthVariants("cull_back"),
	"cull_disabled": spatialDepthVariants("cull_disabled"),
}

func spatialDepthMode(mode string, depth *nap.NIFZBufferPropertyRaw, shadow bool) (string, error) {
	flags, compare := uint16(15), uint32(3)
	if depth != nil {
		flags, compare = depth.Flags, depth.TestFunction
	}
	if shadow {
		flags = (flags | 1) &^ 2
	}
	if flags&3 == 1 && compare == 0 {
		flags &^= 1
	}
	if flags&1 != 0 && compare != 3 {
		return "", fmt.Errorf("spatial BODY needs depth comparison %d", compare)
	}
	if variants, ok := spatialDepthModes[mode]; ok {
		return variants[flags&3], nil
	}
	return spatialDepthVariants(mode)[flags&3], nil
}

func spatialBodyRaster(sh *nap.RestShape, shadow bool) (string, error) {
	return spatialBodyRasterValues(sh.Raster.Depth, sh.Raster.Stencil, shadow)
}

func spatialBodyRasterValues(depth *nap.NIFZBufferPropertyRaw, stencil *nap.NIFStencilPropertyRaw, shadow bool) (string, error) {

	cull, test := "cull_front", ""
	if s := stencil; s != nil {
		if s.Enabled {
			if s.TestFunction > 7 || s.FailAction > 5 || s.ZFailAction > 5 || s.PassAction > 5 {
				return "", fmt.Errorf("unknown spatial stencil test %d or action %d/%d/%d", s.TestFunction, s.FailAction, s.ZFailAction, s.PassAction)
			}

			test = fmt.Sprintf(",stencil_test_%d,stencil_fail_%d,stencil_depth_fail_%d,stencil_pass_%d,stencil_ref_%d,stencil_mask_%d",
				s.TestFunction, s.FailAction, s.ZFailAction, s.PassAction, s.StencilRef&255, s.StencilMask&255)
		}
		switch stencil.DrawMode {
		case 0, 1:
		case 2:
			cull = "cull_back"
		case 3:
			cull = "cull_disabled"
		default:
			return "", fmt.Errorf("unknown spatial cull mode %d", stencil.DrawMode)
		}
	}
	mode, err := spatialDepthMode(cull, depth, shadow)
	if err != nil || shadow {
		return mode, err
	}
	return mode + test, nil
}
