//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "water_native.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/fxcontract"
)

func (w *Window) ObserveWaterCapabilities() (fxcontract.WaterCapabilities, error) {
	if err := w.check(); err != nil {
		return fxcontract.WaterCapabilities{}, err
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return fxcontract.WaterCapabilities{}, err
	}
	if actual.Backend == RendererCompatibility {

		if _, err := observeCurrentSourceDeviceContext(w.RendererIdentity, w.currentShaderCapabilities); err != nil {
			return fxcontract.WaterCapabilities{}, err
		}
	}
	var native C.x5_water_capabilities_v1
	var failure C.x5_win_error
	var ok C.int
	err = w.withNativeCall(func() { ok = C.x5_water_capabilities(w.native, &native, &failure) })
	if ok == 0 {
		err = errors.Join(errors.New(C.GoString(&failure.text[0])), err)
	}
	if err != nil {
		return fxcontract.WaterCapabilities{}, err
	}
	caps := fxcontract.WaterCapabilities{
		Cubemap: native.cubemap != 0, SRGBSamplerRead: native.srgb_sampler_read != 0,
		ExplicitGammaOutput: native.explicit_gamma_output != 0, MaxTextureSize: uint32(native.max_texture_size),
	}
	if native.scene_color_pair == 0 || native.clip_planes == 0 || !caps.Cubemap || actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return caps, nil
	}

	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return fxcontract.WaterCapabilities{}, err
	}
	if w.drawFailure != nil {
		return fxcontract.WaterCapabilities{}, w.drawFailure
	}
	state, err := r.native.observeSourceRenderWindow()
	if err != nil {
		return fxcontract.WaterCapabilities{}, err
	}
	if err = r.current(); err != nil {
		return fxcontract.WaterCapabilities{}, err
	}
	if state.normal.registered && (!w.normalCallbackAttempted || w.drawConsumer == nil || w.drawConsumer.endCheck == nil) {
		return fxcontract.WaterCapabilities{}, errors.New("Water found an unrelated normal callback")
	}
	if r.busy() || w.drawRunning || !idleWaterRD(r.identity, state) {
		return caps, nil
	}
	if _, err = currentSourceClipProgram(plotLandShader); err != nil {
		return fxcontract.WaterCapabilities{}, err
	}
	if err = w.checkSpatialMaterialBudget(fullWaterShader()); err != nil {
		return fxcontract.WaterCapabilities{}, err
	}

	caps.SceneColorPair = native.scene_color_pair != 0
	caps.ClipPlanes = native.clip_planes != 0

	normal, scoped := r.native.(sourceRendererNormal7Native)
	caps.IndependentSelection = scoped && normal == w
	return caps, nil
}

func idleWaterRD(owner sourceRenderIdentity, state sourceRenderWindowState) bool {
	rd, n := state.rd, state.normal
	return owner.valid() && owner.backend == "rd" && state.available && state.known && state.backendReady &&
		state.identity == owner && !state.physicalScopeActive && state.selectedGroup == 0 && state.selectedImage == 0 && state.selectedRenderTarget == 0 &&
		n.available && n.known && !n.active && !n.cleanupPending && n.failure == 0 &&
		rd.device != 0 && rd.driver != 0 && rd.commandBuffer != 0 && rd.recordingOpen && rd.activeToken == 0 &&
		!rd.drawList && !rd.computeList && !rd.raytracingList && !rd.colorPermit && !rd.geometryPermit && !rd.frameSubmissionFailed
}

func (w *Window) SetWaterImageSource(c *assets.Catalog) error {
	if err := w.check(); err != nil {
		return err
	}
	if w.textures.waterCatalog == c {
		return nil
	}

	if w.nativeCallDepth != 0 || w.nativeDraining || w.nativeIterating ||
		w.drawRunning || w.privateSceneScope != nil {
		return errors.New("Water input borrow cannot change during an active native callback/draw")
	}
	if err := w.requireNoLiveWaterMaterials(); err != nil {
		return err
	}
	if c != nil && (w.textures.catalog == nil || w.textures.byPath == nil) {
		return errors.New("Water material source requires the active image profile")
	}
	w.textures.waterCatalog = c
	return nil
}

func (w *Window) requireNoLiveWaterMaterials() error {
	for land := range w.liveLands {
		if land.fullWater != nil {
			return errors.New("Water image configuration still owns a live constructor or cleanup prefix")
		}
	}
	return nil
}
