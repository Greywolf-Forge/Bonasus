//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"

	"bonasusx5/internal/presentation"
)

func currentUnitPacketView(view presentation.UnitCurrentView) error {
	if view.Packet == nil || view.Tree != nil || view.Generated != nil ||
		view.View.Space != -1 || view.View.Import < 0 || view.View.Root < 0 ||
		view.Packet.RootView() != view.View || view.Packet.Source() != view.Source || view.Packet.CullProjection() != view.Cull {
		return errors.New("Unit packet lacks its exclusive Sub import view")
	}
	return nil
}

func (l *Land) appendCurrentUnitPacket(pass *currentUnitDrawPass, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, view presentation.UnitCurrentView, camera presentation.WorldFrame, shift vec3, plotSize float32) (bool, error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil ||
		pass.report.Parent || pass.report.OrdinaryEffect || pass.report.WorldFlag ||
		pass.report.Member != member.Ordinal || pass.prepareTexture != nil {
		return false, errors.New("Unit packet lacks its physical Sub cursor")
	}
	if err := currentUnitPacketView(view); err != nil {
		return false, err
	}
	if pass.report.DegradedPrefix {
		if pass.attempt != nil {
			pass.attempt.Stopped = true
		}
		return false, errors.New("DEGRADE reached unqualified Unit packet after RAW admission refusal")
	}
	packet := view.Packet
	if view.Cull.IsZero() {
		if packet.Camera() != camera {
			return false, errors.New("Unit packet lost its exact immutable retained camera")
		}
	} else if err := view.Cull.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
		return false, err
	}
	unitParticleContext := func() (currentDrawContext, error) {
		if pass.target == nil {
			return l.currentDrawContext(plotSize, shift), nil
		}
		context := pass.context
		if context.sourceClip == nil || pass.sourceCapture == nil || context.waterPlot {
			return context, errors.New("Water Unit particle packet lost its clipped target")
		}
		return context, nil
	}
	particleAxes := func() ([3]float32, [3]float32) { return currentMapParticleAxes(&camera) }
	drawRow := func(index int) (bool, error) {
		rigid, skin, named := packet.OrderedRow(index)
		if row := packet.ParticleRow(index); row != nil {
			if rigid != nil || skin != nil || named != nil || packet.LegacyParticleRow(index) != nil || packet.NamedRigidRow(index) != nil {
				return false, errors.New("Unit particle requires an exclusive culled row")
			}
			if err := packet.CheckUnitParticle(index, row); err != nil {
				return false, err
			}
			context, err := unitParticleContext()
			if err != nil {
				return false, err
			}
			draw, hide := context.appendCurrentParticlePacketRow(pass, row, int32(member.RenderClass), particleAxes)
			if draw != nil || hide != nil {
				return false, errors.Join(draw, hide)
			}
			return true, nil
		}
		if row := packet.LegacyParticleRow(index); row != nil {
			if rigid != nil || skin != nil || named != nil || packet.NamedRigidRow(index) != nil {
				return false, errors.New("Unit particle requires an exclusive culled row")
			}
			if err := packet.CheckUnitLegacyParticle(index, row); err != nil {
				return false, err
			}
			context, err := unitParticleContext()
			if err != nil {
				return false, err
			}
			draw, hide := context.appendCurrentLegacyParticlePacketRow(pass, row, int32(member.RenderClass), particleAxes)
			if draw != nil || hide != nil {
				return false, errors.Join(draw, hide)
			}
			return true, nil
		}
		if row := packet.NamedRigidRow(index); row != nil {
			if rigid != nil || skin != nil || named != nil || packet.ParticleRow(index) != nil || packet.LegacyParticleRow(index) != nil || view.Cull.IsZero() {
				return false, errors.New("Unit flag requires an exclusive culled row")
			}
			if err := view.Cull.CheckRow(index, row.Occurrence()); err != nil {
				return false, err
			}
			if err := row.GeometryBorrow().Admit(); err != nil {
				return false, err
			}
			shape := row.Shape()
			inputs := &packetFlagInputs{row, packet.Camera().CurrentShaderDrawCamera()}
			if done, err := l.appendUnitNamedRigid(pass, body, member, view, nil, &shape, inputs, shift, plotSize); err != nil || !done {
				return done, err
			}
			return true, nil
		}
		switch {
		case rigid != nil && skin == nil && named == nil:
			if !view.Cull.IsZero() {
				if err := view.Cull.CheckRow(index, rigid.Occurrence()); err != nil {
					return false, err
				}
			}
			if err := l.appendCurrentUnitPacketRow(pass, member, view, rigid, shift, plotSize); err != nil {
				return currentRigidPacketFailure(pass, err)
			}
		case skin != nil && rigid == nil && named == nil:
			if !view.Cull.IsZero() {
				if err := view.Cull.CheckRow(index, skin.Occurrence()); err != nil {
					return false, err
				}
			}
			if err := l.appendCurrentUnitSkinCPUPacketRow(pass, member, view, skin, shift, plotSize); err != nil {
				if pass.target != nil {
					return false, err
				}
				return currentUnitDefaultSkinFailure(pass, err)
			}
		case named != nil && rigid == nil && skin == nil:
			if !view.Cull.IsZero() {
				if err := view.Cull.CheckRow(index, named.Occurrence()); err != nil {
					return false, err
				}
			}
			if complete, err := l.appendCurrentUnitNamedSkinPacketRow(pass, body, member, view, named, shift, plotSize); err != nil || !complete {
				return complete, err
			}
		default:
			return false, errors.New("Unit packet lost its exclusive ordered row")
		}
		return true, nil
	}
	for index := 0; index < packet.Len(); index++ {
		partial := len(pass.report.Partial)
		complete, err := drawRow(index)
		if complete && err == nil {
			continue
		}
		if complete, err = l.window.isolateRefusedRow(pass, packetRowItem(packet, index), partial, complete, err); err != nil || !complete {
			return complete, err
		}
	}
	if err := packet.TailError(); err != nil {
		return currentRigidPacketFailure(pass, err)
	}
	return true, nil
}

func (l *Land) appendCurrentUnitPacketRow(pass *currentUnitDrawPass, member presentation.UnitCurrentMember, view presentation.UnitCurrentView, row *nap.CurrentRigidDrawObservation, shift vec3, plotSize float32) error {

	if row == nil {
		return errors.New("Unit packet lost its reached frozen row")
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err
	}
	if err := borrow.Admit(); err != nil {
		return err
	}
	item, shape := row.Occurrence(), row.Shape()
	if item.View != view.View || item.Source != view.Source || item.Particle ||
		item.Object < 0 || uint32(item.Object) != shape.Object || row.ImportIdentity().IsNull() {
		return errors.New("Unit packet row changed its physical import occurrence")
	}
	return l.appendCurrentUnitRigidView(pass, member, view, row, shape, shift, plotSize)
}

func (l *Land) appendCurrentUnitRigidView(pass *currentUnitDrawPass, member presentation.UnitCurrentMember, view presentation.UnitCurrentView, inputs currentRigidDrawOperands, shape nap.RestShape, shift vec3, plotSize float32) error {
	data := shape.CurrentGeometryData()
	allocation, err := data.SourceAllocation()
	if err != nil {
		return err
	}
	value := shape
	if err := l.window.rigidDrawStreams(&value); err != nil {
		return err
	}
	if len(value.Positions) != int(value.Data.VertexCount) {
		return &nap.UnsupportedCurrent{Operation: "rigid Unit packet has no live POSITION or resident SOURCE allocation"}
	}
	primitives, draw := currentRigidPrimitives(&value)
	if !draw {
		return nil
	}
	key := currentUnitGeometry{
		allocation: allocation, view: view.View, source: view.Source,
		object: shape.Object, shadow: view.Shadow,
	}
	parts, geometry, context, err := pass.rigidPartContext(l, plotSize, shift)
	if err != nil {
		return err
	}
	if pass.reached == len(*parts) {
		*parts = append(*parts, spatialPart{})
		*geometry = append(*geometry, key)
	} else if (*geometry)[pass.reached] != key {
		l.releaseCurrentUnitPart(&(*parts)[pass.reached])
		(*geometry)[pass.reached] = key
	}
	part := &(*parts)[pass.reached]

	texture, err := context.bindCurrentUnitRigidOperands(inputs, view.Tree, &value, view.Source, part, int32(member.RenderClass))
	if err != nil {
		return err
	}
	if pass.zeroPass(part, view.Source, shape.Object) {
		return nil
	}
	if view.Packet != nil && pass.attempt != nil {
		pass.attempt.UnitPacketShapes++
	}
	if pass.attempt != nil && pass.attempt.capturePalettes {
		pass.attempt.recordGeometry(UnitGeometrySample{
			Source: view.Source, ViewRoot: view.View.Root, Shape: shape.Object, Partition: -1,
			Rigid: true, Shadow: view.Shadow, Vertices: int(value.Data.VertexCount),
			Triangles: primitives,
			Path:      member.Path, Time: member.Time, PoseTime: member.PoseTime,
		})
	}
	if err := pass.completePart(part, value.Alpha); err != nil {
		return err
	}
	pass.completeBodyMaterial(&value)
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += primitives
	if texture.ref != nil {
		pass.recordUnitBase(view.Source, shape.Object, texture.info)
	}
	if pass.target == nil {
		l.report.UnitPoseSamples++
	}
	return nil
}

func (l *Land) bindUnitPacketFlag(row *packetFlagInputs, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, class int32, plotSize float32, shift vec3) error {
	return l.currentDrawContext(plotSize, shift).bindPacketFlagGeometry(row, l.units.figureRoot, shape, part, program, class)
}

func (c currentDrawContext) bindPacketFlagGeometry(row *packetFlagInputs, parent nodeRef, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, class int32) error {
	if err := program.check(); err != nil {
		return err
	}
	shader, err := row.GeometryShader()
	if err != nil {
		return err
	}
	selection, ok, err := row.GeometryShaderSelection()
	if err != nil {
		return err
	}
	if shader == nil || shader != shape.CurrentShader() || shape.Bones != 0 || !ok || program.flag == nil || program.flag.selection != selection || program.pool.w != c.window {
		return unboundCurrentFlag("packet lost physical program or shader")
	}
	return c.bindNamedRow(row, parent, shape, part, program, class)
}
