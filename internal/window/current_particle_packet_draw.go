//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) appendCurrentParticlePacketRow(pass *currentUnitDrawPass, row *nap.CurrentParticleDrawObservation, class int32, camera presentation.WorldFrame, shift vec3, plotSize float32) (drawErr, hideErr error) {
	context := l.currentDrawContext(plotSize, shift)
	if pass != nil {
		context.deferAlpha = pass.deferAlpha
	}
	return context.appendCurrentParticlePacketRow(pass, row, class, func() ([3]float32, [3]float32) {
		return currentMapParticleAxes(&camera)
	})
}

func currentMapParticleAxes(camera *presentation.WorldFrame) (right, up [3]float32) {
	right = [3]float32{float32(camera.Right[0]), float32(camera.Right[1]), float32(camera.Right[2])}
	up = [3]float32{float32(camera.Up[0]), float32(camera.Up[1]), float32(camera.Up[2])}
	return right, up
}

func (c currentDrawContext) appendCurrentParticlePacketRow(pass *currentUnitDrawPass, row *nap.CurrentParticleDrawObservation, class int32, axes func() (right, up [3]float32)) (drawErr, hideErr error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || row == nil {
		return errors.New("modern particle packet row lacks its retained physical figure"), nil
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err, nil
	}
	streams, err := row.Streams()
	if err != nil {
		return err, nil
	}
	active := int(streams.Active)
	if active == 0 {
		return nil, nil
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err, nil
	}
	pool, err := c.window.SharedGeometryResidency()
	if err != nil {
		return err, nil
	}

	resident, err := pool.acquireParticleData(borrow)
	if err != nil {
		return err, nil
	}
	item := row.Occurrence()
	key := currentUnitGeometry{particle: borrow, view: item.View, source: item.Source, object: uint32(item.Object)}
	return c.appendCurrentParticleType2(pass, row, key, resident, streams, class, axes)
}

type currentParticleType2Operands interface {
	currentParticleMaterialOperands
	OrdinaryBaseSampler() (nap.CurrentOrdinaryBaseSamplerInput, bool)
	GeometryBorrow() nap.CurrentGeometryDrawBorrow
	DrawWorld() (lsystem.DefinitionTransform, error)
	Surface() (nap.RestShape, error)
	SystemRecord() int32
}

func (c currentDrawContext) appendCurrentParticleType2(pass *currentUnitDrawPass, row currentParticleType2Operands,
	key currentUnitGeometry, resident *residentParticleData, streams nap.CurrentParticleDrawStreams,
	class int32, axes func() (right, up [3]float32)) (drawErr, hideErr error) {
	part, err := c.window.currentParticlePart(pass, key, resident)
	if err != nil {
		return err, nil
	}

	if part.node != nil && (c.target.owner != nil || part.displayTarget.owner != nil) {
		if err := c.checkParticleTarget(part.displayTarget); err != nil {
			return err, nil
		}
		if err := c.window.validateSpatialPartTarget(part); err != nil {
			return err, nil
		}
	}
	defer func() {
		if drawErr == nil {
			return
		}

		if part.node != nil {
			hide := scene{w: c.window}
			if c.target.owner != nil || part.displayTarget.owner != nil {
				if part.displayInstance == 0 {
					return
				}
				if hide.objectByID(part.displayInstance) != part.node {
					hideErr = errors.Join(hide.err, errors.New("unfinished particle target instance retired or changed"))
					return
				}
			}
			hide.set(part.node, "set_visible", false)
			hideErr = hide.err
		}
		if hideErr == nil {
			part.visible = false
		}
	}()
	legacy := !key.legacyParticle.IsNull()
	if legacy {

		resident.header = 0x01c00000
	}
	active := int(streams.Active)
	capacity, err := currentParticlePacketCapacity(streams)
	if err != nil && legacy {
		return errors.New("legacy particle streams disagree with their physical capacity"), nil
	}
	if err != nil {
		return err, nil
	}
	world, err := row.DrawWorld()
	if err != nil {
		return err, nil
	}
	right, up := axes()
	if err = reserveCurrentParticleVertices(part, capacity); err != nil {
		return err, nil
	}
	if err = queueCurrentParticlePart(part, resident.pool); err != nil {
		return err, nil
	}
	if err = currentParticlePacketQuadCorners(streams, world, right, up, part.points); err != nil {
		return err, nil
	}
	if err = c.packParticleQuadVertices(streams.Active, streams.Colors, world, part); err != nil {
		return err, nil
	}
	if err = completeCurrentParticleVertices(part, active, world, right, up); err != nil {
		return err, nil
	}

	if err = row.GeometryBorrow().Admit(); err != nil {
		return err, nil
	}
	shape, err := row.Surface()
	if err != nil {
		return err, nil
	}
	texture, err := c.bindCurrentOrdinaryParticleOperands(pass, row, &shape, part, class)
	if err != nil {
		return err, nil
	}
	if pass.zeroPass(part, key.source, key.object) {
		return nil, nil
	}

	if err := pass.completePart(part, shape.Alpha); err != nil {
		return err, nil
	}
	pass.completeBodyMaterial(&shape)
	part.currentParticleReport.Effect = key.source
	part.currentParticleReport.System = uint32(row.SystemRecord())
	part.currentParticleReport.Active, part.currentParticleReport.Capacity = active, capacity
	part.currentParticleReport.Vertices, part.currentParticleReport.Drawn = 4*active, true
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += 2 * active
	pass.report.Textures = append(pass.report.Textures, texture.info)
	pass.report.Particles = append(pass.report.Particles, part.currentParticleReport)
	return nil, nil
}

var _ currentParticleMaterialOperands = (*nap.CurrentParticleDrawObservation)(nil)

func currentParticlePacketCapacity(streams nap.CurrentParticleDrawStreams) (int, error) {
	capacity := int(streams.Capacity)
	if int(streams.Active) > capacity || len(streams.Positions) != capacity || streams.Colors != nil && len(streams.Colors) != capacity {
		return 0, errors.New("modern particle streams disagree with their physical capacity")
	}
	return capacity, nil
}

func currentParticlePacketQuadCorners(streams nap.CurrentParticleDrawStreams, world lsystem.DefinitionTransform, right, up [3]float32, out [][3]float32) error {
	if streams.Active != 0 && streams.Mesh {
		return errors.New("MeshPSysData requires its actual owned Node geometry receiver")
	}
	return presentation.ParticleQuadCorners(streams.Active, streams.Positions, streams.Radii, streams.Sizes, streams.Angles, world, right, up, out)
}
