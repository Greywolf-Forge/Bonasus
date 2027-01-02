//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) appendCurrentUnitSelectedSkin(operands currentUnitNamedSkinOperands, pass *currentUnitDrawPass, view presentation.UnitCurrentView, pose *nap.Pose, shape *nap.RestShape, key currentUnitGeometry, bcPresent, b8Present bool, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, plotSize float32, shift vec3) (bool, error) {
	parts, geometry, storageErr := pass.rigidStorage()
	if storageErr != nil {
		return false, storageErr
	}
	var previous *currentUnitProgram
	if pass.reached < len((*parts)) && (*geometry)[pass.reached] == key {
		previous = (*parts)[pass.reached].currentProgram
	}
	program, selectionRead, drawErr := l.window.selectCurrentUnitDrawProgram(view.Source, shape, previous)
	if drawErr == nil && pass.target != nil {
		if pass.context.sourceClip == nil || pass.sourceCapture == nil {
			return false, errors.New("Unit target lacks clipping or capture")
		}
		program, drawErr = program.sourceClipProgram(*pass.context.sourceClip)
	}

	if drawErr == nil && view.Packet != nil && (program.rawSkin == nil || program.rawSkin.fog) {
		drawErr = &nap.UnsupportedCurrent{Operation: "Unit named Skin packet requires its qualified standard program"}
	}
	if drawErr != nil {
		pass.attempt.recordProgramFailure(view, member, shape, bcPresent, b8Present, selectionRead, drawErr)
	}

	rigid := drawErr == nil && !b8Present && program.rawSkin != nil
	if rigid {
		program, drawErr = program.skinlessProgram()
	}
	if drawErr == nil && !rigid {
		var hardware bool
		hardware, drawErr = operands.CurrentSkinHardwareWithCapabilities(program.pool.currentSkinCapabilities, program)
		if drawErr == nil && !hardware {
			drawErr = &nap.UnsupportedCurrent{Operation: "selected raw Unit program reached an unqualified software/nonpartition dispatch"}
		}
	}
	if drawErr != nil {
		if view.Packet == nil {
			pass.admission = directCurrentDrawRefusal(drawErr)
			if pass.admission != nil && l.window.failurePolicy == Degrade {
				if err := currentRawIsolationBorrows(view.Tree, int(shape.Object)); err != nil {
					pass.report.Partial = append(pass.report.Partial, fmt.Sprintf("%s Geometry%d: %v", view.Source, shape.Object, drawErr))
					pass.isolateAdmission(Strict)
					if pass.attempt != nil {
						pass.attempt.Stopped = true
					}
					return false, err
				}
			}
		} else {

			pass.admission = nil
		}
		if view.Packet != nil {
			if !currentRefusal(drawErr) {
				return false, drawErr
			}
		} else if pass.admission == nil {
			var unsupported *nap.UnsupportedCurrent
			if !errors.As(drawErr, &unsupported) {
				return false, drawErr
			}
		}
		pass.report.Partial = append(pass.report.Partial, fmt.Sprintf("%s Geometry%d: %v", view.Source, shape.Object, drawErr))
		return false, nil
	}
	var partitions *nap.CurrentSkinPartitionView
	draws := 1
	if rigid {
		if key.allocation, drawErr = shape.CurrentGeometryData().StaticSourceAllocation(); drawErr != nil {
			return false, drawErr
		}
	} else {
		handle, drawErr := operands.GeometrySkin()
		if drawErr != nil {
			return false, drawErr
		}
		view, drawErr := operands.SkinPartition(handle)
		if drawErr != nil {
			return false, drawErr
		}
		if partitions, draws = &view, view.Count(); draws == 0 {
			return false, errors.New("selected hardware Skin lost its first partition")
		}
	}
	for partition := 0; partition < draws; partition++ {
		key.partition = partition
		if pass.reached == len((*parts)) {
			(*parts) = append((*parts), spatialPart{})
			(*geometry) = append((*geometry), key)
		} else if (*geometry)[pass.reached] != key {
			l.releaseCurrentUnitPart(&(*parts)[pass.reached])
			(*geometry)[pass.reached] = key
		}
		part := &(*parts)[pass.reached]

		part.currentProgram = retainCurrentUnitPartProgram(program, part.currentProgram)
		triangles, drawErr := l.bindCurrentUnitSkinPartitionOperands(operands, pass, view, pose, shape, partitions, partition, part, body, member, plotSize, shift)
		if drawErr != nil {
			if view.Packet != nil {
				if !currentRefusal(drawErr) {
					return false, drawErr
				}
			} else {
				var unsupported *nap.UnsupportedCurrent
				if !errors.As(drawErr, &unsupported) {
					return false, drawErr
				}
			}
			pass.report.Partial = append(pass.report.Partial, fmt.Sprintf("%s Geometry%d Partition%d: %v", view.Source, shape.Object, partition, drawErr))
			return false, nil
		}
		if err := pass.completePart(part, shape.Alpha); err != nil {
			return false, err
		}
		pass.reached++
		pass.report.Triangles += triangles
	}
	pass.report.Shapes++
	pass.report.Textures = append(pass.report.Textures, program.texture.info)
	l.report.UnitPoseSamples++
	if view.Packet != nil && pass.attempt != nil {
		pass.attempt.UnitPacketShapes++
	}
	return true, nil
}

func (l *Land) appendCurrentUnitNamedSkinPacketRow(pass *currentUnitDrawPass, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, view presentation.UnitCurrentView, row *nap.CurrentNamedSkinDrawObservation, shift vec3, plotSize float32) (bool, error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || body == nil || row == nil {
		return false, errors.New("Unit named Skin packet row lacks its retained physical figure")
	}
	item, shape := row.Occurrence(), row.Shape()
	shader, err := row.GeometryShader()
	if err != nil {
		return false, err
	}
	handle := row.SkinInstance()
	if shader == nil || handle == nil {
		return false, errors.New("Unit named Skin packet row lost its physical BC/B8 family")
	}

	if err := row.GeometryBorrow().Admit(); err != nil {
		return false, err
	}
	if item.View != view.View || item.Source != view.Source || item.Particle ||
		item.Object < 0 || uint32(item.Object) != shape.Object || row.ImportIdentity().IsNull() {
		return false, errors.New("Unit named Skin packet row changed its physical import occurrence")
	}
	key := currentUnitGeometry{view: view.View, source: view.Source, object: shape.Object, shadow: view.Shadow}
	if selected, ok := shape.CurrentShaderSelection(); ok && selected.Technique != nil && isCurrentMechNonShader(selected.Technique) {
		context := l.currentDrawContext(plotSize, shift)
		if pass.target != nil {
			context = pass.context
		}
		before := pass.reached
		done, err := context.appendFixedMechSkin(pass, row, key, int32(member.RenderClass), plotUnitLayer, row.ShaderParameterSnapshot)
		if pass.reached > before && view.Packet != nil && pass.attempt != nil {
			pass.attempt.UnitPacketShapes++
		}
		return done, err
	}
	return l.appendCurrentUnitSelectedSkin(currentUnitNamedSkinObservationOperands{row: row, camera: view.Packet.Camera()},
		pass, view, nil, &shape, key, true, true, body, member, plotSize, shift)
}

func (c currentDrawContext) appendFixedMechSkin(pass *currentUnitDrawPass, row *nap.CurrentNamedSkinDrawObservation, key currentUnitGeometry, class int32, layer int, read func(*nap.CurrentShaderTechnique, int) (nap.CurrentShaderParameterSnapshot, error)) (bool, error) {
	data, err := row.DataBorrow()
	if err != nil {
		return false, err
	}
	if err = data.Admit(); err != nil {
		return false, err
	}
	return c.drawFixedMechSkin(pass, fixedMechRow{row}, row.Shape(), key, class, layer, read)
}

type fixedMechSkin interface {
	CurrentSkinHardwareWithCapabilities(func() (nap.SkinRendererCapabilities, error), nap.SkinShaderReceiver) (bool, error)
	SoftwareShape(*nap.SkinCPUProjection) (nap.RestShape, error)
	DrawTransform() ([12]float64, error)
}

type fixedMechRow struct {
	*nap.CurrentNamedSkinDrawObservation
}

func (r fixedMechRow) SoftwareShape(profile *nap.SkinCPUProjection) (nap.RestShape, error) {
	skin, err := r.SkinRendererBorrow()
	if err != nil {
		return nap.RestShape{}, err
	}
	if err = skin.Admit(); err != nil {
		return nap.RestShape{}, err
	}
	return r.CurrentNamedSkinDrawObservation.SoftwareShape(profile)
}

type fixedMechTree struct {
	currentUnitNamedSkinTreeOperands
	view nap.CurrentView
}

func (v fixedMechTree) DrawTransform() ([12]float64, error) {
	return v.pose.CurrentDrawTransform(v.shape.Object)
}

func (v fixedMechTree) SoftwareShape(profile *nap.SkinCPUProjection) (nap.RestShape, error) {
	pose, err := v.tree.InstanceWithSkinCPUObject(v.view, int(v.shape.Object), profile)
	if err != nil {
		return nap.RestShape{}, err
	}
	pose.Viewpoint, pose.CameraBasis = v.pose.Viewpoint, v.pose.CameraBasis
	if err := pose.Apply(nil); err != nil {
		return nap.RestShape{}, err
	}
	if len(pose.Shapes) != 1 || pose.Shapes[0].Object != v.shape.Object {
		return nap.RestShape{}, errors.New("fixed Skin lost its reached geometry")
	}
	return pose.Shapes[0], nil
}

func (c currentDrawContext) drawFixedMechSkin(pass *currentUnitDrawPass, row fixedMechSkin, sh nap.RestShape, key currentUnitGeometry, class int32, layer int, read func(*nap.CurrentShaderTechnique, int) (nap.CurrentShaderParameterSnapshot, error)) (bool, error) {
	w := c.window
	parts, geometry, err := pass.rigidStorage()
	if err != nil {
		return false, err
	}
	program, err := w.selectCurrentMechNonShaderDrawProgram(key.source, &sh, nil)
	if err != nil {
		return false, err
	}
	hw, err := row.CurrentSkinHardwareWithCapabilities(program.pool.currentSkinCapabilities, program)
	if err != nil {
		return false, err
	}
	if hw {
		return false, unboundCurrentMechNonShader("fixed Skin reached a hardware declaration")
	}
	profile, err := program.pool.SkinCPUProjection()
	if err != nil {
		return false, err
	}
	sh, err = row.SoftwareShape(profile)
	if err != nil {
		return false, err
	}
	if len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
		return true, nil
	}
	if pass.target != nil {
		if c.sourceClip == nil || pass.sourceCapture == nil {
			return false, errors.New("fixed Skin target lacks capture or clipping")
		}
		program, err = program.sourceClipProgram(*c.sourceClip)
		if err != nil {
			return false, err
		}
	}
	key.partition = -1
	i := pass.reached
	if i == len(*parts) {
		*parts = append(*parts, spatialPart{})
		*geometry = append(*geometry, key)
	}
	part := &(*parts)[i]
	if (*geometry)[i] != key || part.currentProgram == nil || part.currentProgram.currentMaterialBase() != program.currentMaterialBase() || part.currentProgram.sourceClipped != program.sourceClipped {
		w.releaseCurrentPart(part)
		(*geometry)[i] = key
		part.currentProgram = program
	}
	program = part.currentProgram
	if err = program.prepareSelectedBind(program.mechFixed.selection.Technique); err != nil {
		return false, err
	}
	parent := c.unitParent
	if layer == ordinarySceneLayer {
		parent = c.parent
	}
	if err = c.bindNamedSoftwareGeometry(row, &sh, part, class, 2, parent, layer); err != nil {
		return false, err
	}
	if err = w.publishFixedMech(&pass.report, &sh, part, program, read); err != nil {
		return false, err
	}
	s := scene{w: w}
	s.set(part.node, "set_visible", true)
	if s.err != nil {
		return false, s.err
	}
	part.visible = true
	if err = pass.completePart(part, sh.Alpha); err != nil {
		return false, err
	}
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += len(sh.Data.TriangleIndices) / 3
	pass.report.Textures = append(pass.report.Textures, part.currentProgram.texture.info)
	if c.legacyMap != nil {
		c.legacyMap.report.UnitPoseSamples++
	}
	return true, nil
}
