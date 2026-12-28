//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/window"
)

type worldWaterDrawReport struct {
	Incarnation                      uint32
	MapGenerationCalls               uint64
	UnitFrame                        uint64
	BeforeDraw, AfterStep            window.DrawProgress
	StepAccepted                     bool
	TileSHA256                       string
	WaterPlan                        fxcontract.WaterPlan
	CaptureRequired, CaptureComplete bool
	Scene                            worldWaterDrawScene
}

type worldWaterDrawScene struct {
	Width, Height, Player, Team, Visible int
	WrapX, WrapY                         bool
	CameraX, CameraY, Zoom               float32
	Water                                worldWaterDrawMaterial
	WaterRecording                       window.WaterRecordingReport
}

type worldWaterDrawMaterial struct {
	Patches  int
	SourceUV worldWaterDrawPublication
}

type worldWaterDrawPublication struct {
	Incarnation uint32
	Ordinal     uint64
}

func observeCompletedWorldWaterDraw(completed *sourceTextureDrawCompletion, after window.DrawProgress, plan *fxcontract.WaterPlan, scene window.LandReport) *worldWaterDrawReport {
	if completed == nil || !completed.projected || !completed.stepAccepted ||
		after.Begun != completed.progress.Begun || after.Begun == 0 || after.Completed < after.Begun ||
		!completed.entered || !completed.endCalled || completed.waterEnd != window.WaterEndSampled ||
		completed.capture && !completed.captureComplete ||
		completed.world == nil || !completed.world.mapGenerationKnown || completed.world.surface == nil ||
		completed.publication == nil || completed.publication.Frame != completed.frame ||
		len(completed.publication.Partial) != 0 || plan == nil ||
		plan.Capability != fxcontract.WaterColonization {
		return nil
	}
	recording, water := scene.WaterRecording, scene.Water
	if recording == nil || water == nil || water.SourceUV == nil || water.Seconds != nil ||
		recording.Incarnation != completed.frame.Incarnation || recording.Ordinal != completed.frame.Ordinal ||
		recording.DrawBegun != completed.progress.Begun ||
		water.SourceUV.Incarnation != recording.Incarnation || water.SourceUV.Ordinal != recording.Ordinal ||
		recording.Reflection.Operations <= 0 || recording.Refraction.Operations <= 0 {
		return nil
	}
	return &worldWaterDrawReport{
		Incarnation: completed.frame.Incarnation, MapGenerationCalls: completed.world.mapGenerationCalls, UnitFrame: completed.frame.Ordinal,
		BeforeDraw: completed.progress, AfterStep: after, StepAccepted: completed.stepAccepted,
		TileSHA256: completed.world.surface.TileSHA256(),
		WaterPlan:  *plan, CaptureRequired: completed.capture, CaptureComplete: completed.captureComplete,
		Scene: worldWaterDrawScene{
			Width: scene.Width, Height: scene.Height, Player: scene.Player, Team: scene.Team,
			Visible: scene.Visible, WrapX: scene.WrapX, WrapY: scene.WrapY,
			CameraX: scene.CameraX, CameraY: scene.CameraY, Zoom: scene.Zoom,
			Water: worldWaterDrawMaterial{
				Patches: water.Patches,
				SourceUV: worldWaterDrawPublication{
					Incarnation: water.SourceUV.Incarnation, Ordinal: water.SourceUV.Ordinal,
				},
			},
			WaterRecording: *recording,
		},
	}
}
