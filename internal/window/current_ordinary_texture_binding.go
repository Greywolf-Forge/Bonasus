//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/nap"
)

type UnitTextureError struct {
	Draw             UnitDrawSource
	Source, Filename string
	Object           uint32
}

func (pass *currentUnitDrawPass) recordUnitBase(source string, object uint32, texture SceneTexture) {
	pass.report.Textures = append(pass.report.Textures, texture)
	if a := pass.attempt; texture.ErrorTexture && a != nil && a.captureOrdinaryTextures {
		a.TextureErrors = append(a.TextureErrors, UnitTextureError{Draw: a.FailureSource, Source: source, Object: object, Filename: texture.Path})
	}
}

type UnitOrdinaryTextureBinding struct {
	Draw                UnitDrawSource
	SegmentComplete     bool
	DrawBegun           uint64
	NIFSource           string
	View                nap.CurrentView
	GeometryObject      int
	MapSlot             int
	SourceRecord        int32
	SourceFilename      string
	SourceFilenameKnown bool
	ResidentAddress     string
	NativeAddress       string
	BoundNativeAddress  string
	Width, Height       uint32
	MipCount            uint32
	ExtraLevels         int
	RendererFormat      uint32
	NativeFormat        int32
	ErrorTexture        bool
}

func captureCurrentOrdinaryTextureBinding(source *nap.CurrentSourceTextureObservation, resident *residentSourceTexture, descriptor nap.NIFTextureDescriptorRaw, slot int) UnitOrdinaryTextureBinding {
	filename, known := source.Filename()
	return UnitOrdinaryTextureBinding{
		MapSlot: slot, SourceRecord: descriptor.SourceTexture,
		SourceFilename: filename, SourceFilenameKnown: known,
		ResidentAddress: fmt.Sprintf("%p", resident), NativeAddress: fmt.Sprintf("%p", resident.native),
		Width: resident.width, Height: resident.height, MipCount: resident.levels,
		ExtraLevels: len(resident.extra), RendererFormat: resident.rendererFormat,
		NativeFormat: resident.nativeFormat, ErrorTexture: resident.errorTexture,
	}
}

func (c currentDrawContext) recordOrdinaryTextureBinding(binding *UnitOrdinaryTextureBinding, part *spatialPart, bindErr error) {
	if c.attempt == nil || !c.attempt.captureOrdinaryTextures || binding == nil || bindErr != nil {
		return
	}
	sample := *binding
	sample.Draw, sample.SegmentComplete, sample.DrawBegun = c.attempt.FailureSource, false, 0
	sample.BoundNativeAddress = fmt.Sprintf("%p", part.currentBaseTexture)
	if c.window != nil && c.window.drawRunning {
		sample.DrawBegun = c.window.drawFrame.Begun
	}
	c.attempt.OrdinaryTextureBindings = append(c.attempt.OrdinaryTextureBindings, sample)
}
