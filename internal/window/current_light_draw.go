//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

type currentLightDrawBorrow struct {
	frame      *SourceFrameV2
	window     *Window
	land       *Land
	parent     nodeRef
	row        *nap.CurrentRigidDrawObservation
	occurrence nap.CurrentDrawObject
	importID   nap.CurrentImportIdentity
	geometry   nap.CurrentGeometryDrawBorrow
	data       nap.CurrentGeometryDataDrawBorrow
}

func (c currentDrawContext) borrowCurrentLightRow(row *nap.CurrentRigidDrawObservation, data nap.CurrentGeometryDataDrawBorrow) *currentLightDrawBorrow {
	if row == nil || row.IsCommonContour() || row.IsPlotContour() ||
		c.sourceFrame == nil || c.window == nil || c.legacyMap == nil ||
		c.waterPlot || c.sourceClip != nil || c.target.owner != nil || c.space.kind != currentDrawMap {
		return nil
	}
	return &currentLightDrawBorrow{frame: c.sourceFrame, window: c.window, land: c.legacyMap,
		parent: c.parent, row: row, occurrence: row.Occurrence(), importID: row.ImportIdentity(),
		geometry: row.GeometryBorrow(), data: data}
}

func (b *currentLightDrawBorrow) admit(c currentDrawContext, row *nap.CurrentRigidDrawObservation, sh *nap.RestShape) error {
	if b == nil || b.frame == nil || b.window == nil || b.land == nil || b.row == nil ||
		row == nil || row != b.row || row.IsCommonContour() || row.IsPlotContour() ||
		c.window != b.window || c.legacyMap != b.land || c.sourceFrame != b.frame ||
		c.parent != b.parent || c.waterPlot || c.sourceClip != nil || c.target.owner != nil ||
		c.space.kind != currentDrawMap || b.land.window != b.window || b.land.units == nil ||
		b.parent == nil || b.parent != b.land.units.port || b.frame.land != b.land ||
		b.frame.renderer == nil || b.frame.renderer.window != b.window ||
		b.frame.renderer != b.window.sourceRendererFrameBinding ||
		b.importID.IsNull() || row.ImportIdentity() != b.importID ||
		row.Occurrence() != b.occurrence || row.GeometryBorrow() != b.geometry {
		return errors.New("CURRENT light bind changed its ordinary Window/frame/row owner")
	}
	if err := b.geometry.Admit(); err != nil {
		return err
	}
	actualData, err := row.DataBorrow()
	if err != nil {
		return err
	}
	if !actualData.SameOwner(b.data) {
		return errors.New("CURRENT light bind changed its admitted GeometryData owner")
	}
	if err = actualData.Admit(); err != nil {
		return err
	}
	if sh == nil || sh.CurrentGeometryData() == nil {
		return errors.New("CURRENT light bind has no physical shape Data")
	}
	actualShape := row.Shape()
	if sh.Object != actualShape.Object || sh.CurrentGeometryData() != actualShape.CurrentGeometryData() ||
		sh.Material != actualShape.Material || sh.Texturing != actualShape.Texturing ||
		sh.Raster.Vertex != actualShape.Raster.Vertex || sh.Specular != actualShape.Specular ||
		sh.Shader != actualShape.Shader || sh.Bones != actualShape.Bones || sh.SkinIssue != actualShape.SkinIssue {
		return errors.New("CURRENT light bind substituted the row's reached material or geometry")
	}
	shapeData, err := sh.CurrentGeometryData().DrawBorrow()
	if err != nil {
		return err
	}
	if !shapeData.SameOwner(actualData) {
		return errors.New("CURRENT light bind shape does not name its row's physical Data")
	}
	if err = b.window.check(); err != nil {
		return err
	}
	viewport, target, err := b.window.sourceViewportTarget(b.parent)
	if err != nil {
		return err
	}
	if viewport != b.frame.target.viewport || target != b.frame.target.target ||
		b.frame.target.window != SourceWindowRID(b.frame.renderer.identity.window) {
		return errors.New("CURRENT light bind changed the held ordinary viewport target")
	}
	return b.land.checkSourceEarlyBegin(b.frame)
}

func currentLightProgramForShape(sh *nap.RestShape) (nap.CurrentLightProgram, error) {
	if sh == nil {
		return nap.CurrentLightProgram{}, errors.New("CURRENT light program has no reached shape")
	}
	if sh.Texturing != nil && sh.Texturing.ApplyMode == 0 &&
		len(sh.Texturing.Textures) != 0 && sh.Texturing.Textures[0].Enabled {
		base, known, err := sh.Texturing.Textures[0].ObserveCurrentSourceTexture()
		if err != nil {
			return nap.CurrentLightProgram{}, err
		}
		if !known {
			return nap.CurrentLightProgram{}, errors.New("CURRENT REPLACE has no observed BASE word")
		}
		if base != nil {
			return nap.CurrentLightProgram{Observed: true, ReplaceWithBase: true}, nil
		}
	}
	mode := sh.Raster.Vertex
	if mode == nil {
		return nap.CurrentLightProgram{}, errors.New("CURRENT light program lacks its reached Vertex property")
	}
	if mode.Light > 7 || mode.Vertex > 7 {
		return nap.CurrentLightProgram{}, errors.New("CURRENT light program exceeds its source 3-bit fields")
	}
	return nap.CurrentLightProgram{Observed: true, LightMode: uint8(mode.Light), MaterialSource: uint8(mode.Vertex)}, nil
}

func currentLight0ColorCandidate(sh *nap.RestShape) bool {
	return sh != nil && sh.Texturing != nil && sh.Texturing.ApplyMode == 2 &&
		sh.Raster.Vertex != nil && sh.Raster.Vertex.Light == 0 &&
		(sh.Raster.Vertex.Vertex == 0 || sh.Raster.Vertex.Vertex == 2) &&
		(sh.Data.HasVertexColors || len(sh.Data.VertexColors) != 0)
}

func (c currentDrawContext) bindCurrentOrdinaryLight(inputs currentRigidDrawOperands, sh *nap.RestShape, required bool) (nap.CurrentLightBindObservation, bool, error) {
	refuse := func(detail string) (nap.CurrentLightBindObservation, bool, error) {
		return nap.CurrentLightBindObservation{}, false, &nap.UnsupportedCurrent{Operation: "CURRENT Light0/COLOR0: " + detail}
	}
	row, rowOK := inputs.(*nap.CurrentRigidDrawObservation)
	if c.lightDraw == nil || !rowOK || row == nil {
		if required {
			return refuse("requires the ordinary row's actual early frame and physical owner")
		}
		return nap.CurrentLightBindObservation{}, false, nil
	}
	if !required && (c.window == nil || !c.window.currentLightHistoryKnown()) {
		return nap.CurrentLightBindObservation{}, false, nil
	}
	if err := c.lightDraw.admit(c, row, sh); err != nil {
		return nap.CurrentLightBindObservation{}, false, err
	}
	program, err := currentLightProgramForShape(sh)
	if err != nil {
		return nap.CurrentLightBindObservation{}, false, err
	}
	observed, err := c.window.bindCurrentLightFrame(c.sourceFrame, program,
		func() (nap.CurrentEffectStateIdentity, []nap.CurrentBoundLight, error) {
			state, err := row.EffectState()
			if err != nil {
				return nap.CurrentEffectStateIdentity{}, nil, err
			}
			lights, err := row.LightBindings()
			if err != nil {
				return state, nil, err
			}
			for _, light := range lights {
				if err := light.Admit(); err != nil {
					return state, lights, err
				}
			}
			return state, lights, nil
		})
	if err != nil {
		return observed, false, err
	}
	return observed, true, nil
}

func (c currentDrawContext) invalidateUntrackedCurrentLight(tracked bool) {
	if !tracked && c.window != nil {
		c.window.untrackedLightWrite("CURRENT material publication has no complete same-Window ordinary light bind history")
	}
}
