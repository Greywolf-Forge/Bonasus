// SPDX-License-Identifier: MIT
package terrain

import "bonasusx5/internal/presentation"

type PlotPoseDomain uint8

const (
	PlotPoseUnbound PlotPoseDomain = iota
	PlotPoseLegacy
	PlotPoseSource
)

type PlotPosePhase uint8

const (
	PlotPoseActors PlotPosePhase = iota + 1
	PlotPoseBase
	PlotSelectFrozen
	PlotReadRootWorld
	PlotPrepareDraw
	PlotCaptureWater
)

type PlotPoseRequest struct {
	Incarnation              uint32
	Serial, Generation       uint64
	Publication              *PlotCurrent
	Phase                    PlotPosePhase
	PoseTime                 float32
	Host                     PlotHostState
	FrameOrdinal             uint64
	Part                     PlotEntityPart
	Frozen                   bool
	ParentFlags, GroundFlags uint32
	Result                   *PlotFrameResult
	Water                    *PlotWaterRequest
	DrawView                 *presentation.WorldFrame
}

type PlotWaterRequest struct {
	Scope  presentation.WaterPlotScope
	Result **presentation.WaterPlotDraw
}

type PlotFrameResult struct {
	RootWorld [3]float32
	Completed bool
}

func (r PlotPoseRequest) FrameOperation() bool {
	return r.Phase == PlotSelectFrozen || r.Phase == PlotReadRootWorld || r.Phase == PlotPrepareDraw || r.Phase == PlotCaptureWater
}

func (r PlotPoseRequest) ValidShape() bool {
	if r.Phase != PlotCaptureWater && r.Water != nil {
		return false
	}
	switch r.Phase {
	case PlotCaptureWater:
		if r.Water == nil || r.Water.Result == nil || *r.Water.Result != nil || r.Result != nil || r.DrawView == nil ||
			r.Frozen || r.Part != PlotParentEntityBody || r.Publication == nil || r.Publication.Parent == nil {
			return false
		}
		s := r.Water.Scope
		return s.Valid() && s.Incarnation == r.Incarnation && s.Ordinal == r.FrameOrdinal && s.Camera == *r.DrawView &&
			s.Owner.Serial == r.Serial && s.Owner.Generation == r.Generation
	case PlotPoseActors, PlotPoseBase:
		return r.Publication != nil && r.Publication.Parent != nil && r.Result == nil && r.DrawView == nil
	case PlotSelectFrozen:
		return r.FrameOrdinal != 0 && r.Part == PlotParentEntityBody && r.Result == nil && r.DrawView == nil
	case PlotReadRootWorld:
		return r.FrameOrdinal != 0 && r.Publication != nil &&
			(r.Part == PlotParentEntityBody || r.Part == PlotGroundEntityBody) &&
			r.Result != nil && !r.Result.Completed && r.DrawView == nil
	case PlotPrepareDraw:
		return r.FrameOrdinal != 0 && (r.Part == PlotParentEntityBody || r.Part == PlotGroundEntityBody) && r.Result == nil && r.DrawView != nil
	default:
		return false
	}
}
