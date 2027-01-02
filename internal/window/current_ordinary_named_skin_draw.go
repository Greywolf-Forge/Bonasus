//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

func (p *currentUnitRawSkinProgram) ordinaryMapSkin() bool {
	if p == nil || p.mech {
		return false
	}
	families := 0
	for _, selected := range [...]bool{p.directBaseUV, p.fog, p.gloss} {
		if selected {
			families++
		}
	}
	return families == 1
}

func ordinaryTeamColor(technique *nap.CurrentShaderTechnique) ([4]float32, error) {
	effect, _ := technique.Compiled()
	if effect != nil {
		for index := range effect.Parameters {
			if effect.Parameters[index].Name != "f3TeamColor" {
				continue
			}
			if err := technique.ApplyGlobalVector(index); err != nil {
				return [4]float32{}, err
			}
			value, err := technique.ParameterSnapshot(index)
			if err != nil {
				return [4]float32{}, err
			}
			if len(value.Words) < 3 {
				return [4]float32{}, errors.New("team color GLOBAL is not a float3")
			}
			color := [4]float32{3: 1}
			for i := range 3 {
				color[i] = math.Float32frombits(value.Words[i])
			}
			return color, nil
		}
	}
	return [4]float32{}, &nap.UnsupportedCurrent{Operation: "team Skin effect has no f3TeamColor"}
}

func (c currentDrawContext) appendCurrentOrdinaryNamedSkinObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, class int32) error {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || tree == nil || pose == nil || shape == nil {
		return errors.New("ordinary named Skin lacks its reached figure/CURRENT projection")
	}
	operands := currentUnitNamedSkinTreeOperands{tree: tree, pose: pose, shape: shape}
	return c.appendCurrentOrdinaryNamedSkinOperands(pass, operands, item, shape, class)
}

func (c currentDrawContext) appendCurrentOrdinaryNamedSkinOperands(pass *currentUnitDrawPass, operands currentUnitNamedSkinOperands, item nap.CurrentDrawObject, shape *nap.RestShape, class int32) error {
	w, l := c.window, c.legacyMap
	if w != nil && operands != nil && shape != nil && (l != nil || c.privateCamera != nil && pass.sourceCapture != nil) {
		key := currentUnitGeometry{view: item.View, source: item.Source, object: shape.Object}
		if sel, ok := shape.CurrentShaderSelection(); ok && sel.Technique != nil {
			pool, err := w.SharedGeometryResidency()
			if err != nil {
				return err
			}
			if factory := pool.findUnitFactoryProgram(sel.Technique); factory != nil && factory.fx != nil {
				live, ok := operands.(currentUnitNamedSkinTreeOperands)
				if !ok || shape.CurrentShader() == nil {
					return &nap.UnsupportedCurrent{Operation: "effect requires the active Geometry occurrence"}
				}
				return c.appendSkinFX(pass, live, item, key, sel, factory, class)
			}
		}
	}
	if w == nil || (l == nil && (c.privateModel == nil || c.privateModel.UnitLight == nil || c.privateModel.Light.Provenance() != pass.canonicalSun || pass.target != nil || pass.sourceCapture == nil)) {
		return &nap.UnsupportedCurrent{Operation: "ordinary named Skin requires its actual selected program receiver and light"}
	}
	parts, geometry, err := pass.rigidStorage()
	if err != nil {
		return err
	}
	if operands == nil || shape == nil {
		return errors.New("ordinary named Skin lost its reached operands")
	}
	key := currentUnitGeometry{view: item.View, source: item.Source, object: shape.Object}
	if pass.target != nil {
		frozen, ok := operands.(currentUnitNamedSkinObservationOperands)
		if !ok || frozen.row == nil || !pass.context.waterPlot || pass.context.window != w || pass.context.sourceClip == nil || pass.sourceCapture == nil {
			return errors.New("target named Skin requires its immutable Plot row and clipped material capture")
		}

		if frozen.row.SkinInstance() != nil {
			key.skin, err = frozen.row.SkinRendererBorrow()
			if err != nil {
				return err
			}
		}
	}
	rigid := false
	if shape.Bones == 0 {
		handle, e := operands.GeometrySkin()
		if e != nil {
			return e
		}
		if handle == nil {
			data := shape.CurrentGeometryData()
			if frozen, ok := operands.(currentUnitNamedSkinObservationOperands); ok {
				key.skinData, err = frozen.row.DataBorrow()
			} else {
				key.skinData, err = data.DrawBorrow()
			}
			if err != nil {
				return err
			}
			key.allocation, err = data.StaticSourceAllocation()
			if err != nil {
				return err
			}
			rigid = true
		}
	}
	if selected, ok := shape.CurrentShaderSelection(); ok && isCurrentFlag(selected.Technique) {
		if live, ok := operands.(currentUnitNamedSkinTreeOperands); ok && !rigid && pass.target == nil {
			return c.appendTreeFlagSkin(pass, live, item, key, class)
		}
		frozen, ok := operands.(currentUnitNamedSkinObservationOperands)
		if !ok || pass.target == nil {
			return unboundCurrentFlag("requires its frozen row in a clipped target")
		}
		row := &packetFlagInputs{liveNamedRow{frozen.row}, frozen.camera.CurrentShaderDrawCamera()}
		return pass.context.appendRigidFlag(pass, row, item, shape, pass.unitLight, class)
	}
	if selected, ok := shape.CurrentShaderSelection(); ok && l != nil && isCurrentMechNonShader(selected.Technique) {
		return c.appendPlotFixedMech(pass, operands, item, key, class, selected)
	}
	var previous *currentUnitProgram
	if pass.reached < len(*parts) && (*geometry)[pass.reached] == key {
		previous = (*parts)[pass.reached].currentProgram.currentMaterialBase()
	}
	var program *currentUnitProgram
	frozen, observed := operands.(currentUnitNamedSkinObservationOperands)
	if observed {
		shader, shaderErr := frozen.row.GeometryShader()
		if shaderErr != nil {
			return shaderErr
		}
		selection, selected, selectionErr := frozen.row.GeometryShaderSelection()
		if selectionErr != nil {
			return selectionErr
		}
		program, _, err = w.selectCurrentObservedProgram(item.Source, shape, previous, selection, selected, shader)
	} else if selection, ok := shape.CurrentShaderSelection(); l == nil && ok && selection.Technique != nil &&
		selection.Technique.Source().EffectSHA256 == currentUnitMechEffectSHA {
		var input *immediateMechOperands
		program, input, err = c.privateMechProgram(item, selection, operands)
		if err == nil && isCurrentMechNonShader(selection.Technique) {
			return c.appendPrivateFixedMech(pass, operands.(currentUnitNamedSkinTreeOperands).tree, item, input, key, class)
		}
		operands = input
	} else {
		program, _, err = w.selectCurrentUnitDrawProgram(item.Source, shape, previous)
	}
	if err != nil {
		return err
	}

	profile := program.rawSkin
	if l == nil {
		_, mech := operands.(*immediateMechOperands)
		if profile == nil || profile.mech != mech {
			return &nap.UnsupportedCurrent{Operation: "private named Skin lacks its selected scene program"}
		}
	} else if profile != nil && profile.mech {
		if operands, err = c.mapMech(pass, operands, item, shape, program); err != nil {
			return err
		}
	} else if !profile.ordinaryMapSkin() {
		return &nap.UnsupportedCurrent{Operation: "ordinary named Skin requires a qualified standard map program"}
	}
	var view nap.CurrentSkinPartitionView
	var partitions *nap.CurrentSkinPartitionView
	draws := 1
	if rigid {
		if profile.selection.Declaration == nil || profile.selection.Palette.Rows != 3 {
			return &nap.UnsupportedCurrent{Operation: "rigid raw draw requires its actual three-row Skin declaration"}
		}
	} else {
		hardware, err := operands.CurrentSkinHardwareWithCapabilities(program.pool.currentSkinCapabilities, program)
		if err != nil {
			return err
		}
		if !hardware {
			return &nap.UnsupportedCurrent{Operation: "ordinary named Skin reached an unqualified software/nonpartition dispatch"}
		}
		handle, err := operands.GeometrySkin()
		if err != nil {
			return err
		}
		view, err = operands.SkinPartition(handle)
		if err != nil {
			return err
		}
		partitions = &view
		draws = view.Count()
		if draws == 0 {
			return errors.New("ordinary selected hardware Skin lost its first partition")
		}
	}

	context := currentNamedSkinBindContext{
		report:      &pass.report,
		renderLayer: ordinarySceneLayer, renderClass: int(class), light: pass.unitLight, mechLight: pass.mechLight,
	}
	if pass.target != nil {
		program, err = program.sourceClipProgram(*pass.context.sourceClip)
		if err != nil {
			return err
		}
		if profile.fog {
			operands = currentPlotFOWOperands{frozen}
		}
		context.root, context.draw = pass.context.parent, &pass.context
	} else if l == nil {
		context.root, context.draw, context.light = c.parent, &c, c.privateModel.UnitLight
		context.mechLight = c.privateModel.MechLight
	} else {
		context.root = l.units.port
		context.globalTeam = profile.team
	}

	if rigid {
		program, err = program.skinlessProgram()
		if err != nil {
			return err
		}
	} else if pass.target == nil && program.poseProgram {
		program, err = program.targetSkinProgram(program.code, false, false)
		if err != nil {
			return err
		}
	}
	for partition := 0; partition < draws; partition++ {
		key.partition = partition
		if pass.reached == len(*parts) {
			*parts = append(*parts, spatialPart{})
			*geometry = append(*geometry, key)
		} else if (*geometry)[pass.reached] != key {
			w.releaseCurrentPart(&(*parts)[pass.reached])
			(*geometry)[pass.reached] = key
		}
		part := &(*parts)[pass.reached]
		part.currentProgram = retainCurrentUnitPartProgram(program, part.currentProgram)
		triangles, err := w.bindCurrentNamedVertices(l, operands, context, shape, partitions, partition, part, c.space.plot, c.space.shift)
		if err != nil {
			return fmt.Errorf("ordinary named Skin Geometry%d Partition%d: %w", shape.Object, partition, err)
		}
		if err := pass.completePart(part, shape.Alpha); err != nil {
			return err
		}

		pass.reached++
		pass.report.Triangles += triangles
	}
	pass.report.Shapes++
	pass.report.Textures = append(pass.report.Textures, program.texture.info)
	return nil
}

type currentPlotFOWOperands struct {
	currentUnitNamedSkinObservationOperands
}

func (v currentPlotFOWOperands) ApplyGlobalMatrix(technique *nap.CurrentShaderTechnique, index int) error {
	return technique.ApplyGlobalMatrix(index)
}
