//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (l *Land) appendCurrentSymbolPacketRow(pass *currentUnitDrawPass, row *nap.CurrentNamedRigidDrawObservation,
	class int32, shift vec3, plotSize float32) (drawErr, hideErr error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || row == nil {
		return errors.New("named rigid packet lacks its retained physical figure"), nil
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err, nil
	}
	selection, selected, err := row.GeometryShaderSelection()
	if err != nil {
		return err, nil
	}
	if !selected {
		return unboundCurrentSymbol("packet has no actual selected BC"), nil
	}
	profile, err := currentSymbolSelection(selection)
	if err != nil {
		return err, nil
	}
	shader, err := row.GeometryShader()
	if err != nil {
		return err, nil
	}
	item, shape := row.Occurrence(), row.Shape()
	if shader == nil || shader != selection.Shader || shader != shape.CurrentShader() || shape.Bones != 0 {
		return unboundCurrentSymbol("packet lost its named NULL B8 physical Geometry"), nil
	}
	pool, err := l.window.SharedGeometryResidency()
	if err != nil {
		return err, nil
	}
	if err := pool.checkShaderTechniqueOwner(selection.Technique); err != nil {
		return err, nil
	}
	raster, err := currentSymbolRaster(shape.Raster.Stencil)
	if err != nil {
		return err, nil
	}

	var program *currentUnitProgram
	for _, retained := range pool.unitPrograms {
		if retained.materialBase == nil && retained.symbol != nil && retained.symbol.selection == profile.selection &&
			retained.symbol.raster == raster && retained.source == item.Source {
			program = retained
			break
		}
	}
	if program == nil {
		return unboundCurrentSymbol("packet lacks its reached synchronous program lease"), nil
	}
	if err := program.validateSymbol(item.Source, &shape); err != nil {
		return err, nil
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err, nil
	}
	physical, err := borrow.RendererData()
	if err != nil {
		return err, nil
	}
	resident, ok := physical.(*residentGeometry)
	if ok && resident != nil && resident.sourceType1 {
		if err := completeCurrentSourceType1(row, pool, borrow, resident); err != nil {
			return err, nil
		}
	}
	if !ok || resident == nil || resident.pool != pool || resident.native == nil || !resident.GeometryReady() {
		return unboundCurrentSymbol("packet requires its current ready SOURCE Data renderer slot"), nil
	}
	allocation, err := shape.CurrentGeometryData().StaticSourceAllocation()
	if err != nil {
		return err, nil
	}
	world, err := row.DrawTransform()
	if err != nil {
		return err, nil
	}
	bind := func(value *nap.RestShape, part *spatialPart) (texture cachedTexture, err error) {
		defer func() {
			if err == nil {
				return
			}
			if part.node != nil {
				s := scene{w: l.window}
				s.set(part.node, "set_visible", false)
				hideErr = s.err
			}
			if hideErr == nil {
				part.visible = false
			}
		}()
		active := retainCurrentUnitPartProgram(program, part.currentProgram)
		if part.currentProgram != active {
			l.releaseCurrentUnitPart(part)
			part.currentProgram = active
		}

		if err := l.currentDrawContext(plotSize, shift).bindCurrentNamedRigidResident(l.units.port, value, part, active, selection, resident, world, class); err != nil {
			return texture, err
		}
		if err := l.publishCurrentSymbolMaterial(row, value, part, active, func(parameter int, result uint32) {
			pass.report.ShaderDescriptorResults = append(pass.report.ShaderDescriptorResults, ShaderDescriptorResult{Shape: value.Object, Parameter: parameter, Result: result})
		}); err != nil {
			return texture, err
		}
		s := scene{w: l.window}
		s.set(part.node, "set_visible", true)
		part.visible = s.err == nil
		return part.currentProgram.texture, s.err
	}

	drawErr = l.appendCurrentRigidAllocatedPart(pass, item, &shape, allocation, bind)
	return drawErr, hideErr
}
