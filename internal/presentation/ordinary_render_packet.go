// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type OrdinaryRenderPacket struct {
	cull          nap.CurrentCullProjection
	identity      nap.CurrentImportIdentity
	generatedRoot GeneratedModelRootIdentity
	rootView      nap.CurrentView
	source        string
	camera        WorldFrame
	currentRenderRows
}

func (p *OrdinaryRenderPacket) RootView() nap.CurrentView                 { return p.rootView }
func (p *OrdinaryRenderPacket) Source() string                            { return p.source }
func (p *OrdinaryRenderPacket) Camera() WorldFrame                        { return p.camera }
func (p *OrdinaryRenderPacket) CullProjection() nap.CurrentCullProjection { return p.cull }

func CaptureOrdinaryRigidRenderPacket(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame) (*OrdinaryEffectDraw, error) {
	if err := ordinaryRenderPacketOrigin(origin, root); err != nil {
		return nil, err
	}
	if err := origin.Tree().PrepareDrawFor(root, nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
		return nil, err
	}
	return CapturePreparedOrdinaryRigidRenderPacket(origin, root, source, class, key, flag, camera)
}

func CaptureOrdinaryEffectDrawForCamera(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, process *ParticleProcess) (*OrdinaryEffectDraw, error) {
	if err := ordinaryRenderPacketOrigin(origin, root); err != nil {
		return nil, err
	}
	if err := origin.Tree().PrepareDrawFor(root, nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
		return nil, err
	}
	return CapturePreparedOrdinaryEffectDrawForCamera(origin, root, source, class, key, flag, camera, process)
}

func CapturePreparedOrdinaryEffectDrawForCamera(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, process *ParticleProcess) (*OrdinaryEffectDraw, error) {
	draw, legacyFamily, err := capturePreparedOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, true, nil)
	if err != nil {
		return nil, err
	}
	if legacyFamily != 0 {
		return CapturePreparedOrdinaryEffectDraw(origin, root, source, class, key, flag, process)
	}
	return draw, nil
}

func CapturePreparedOrdinaryRigidRenderPacket(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame) (*OrdinaryEffectDraw, error) {
	draw, _, err := capturePreparedOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, false, nil)
	return draw, err
}

func CapturePreparedPlotContourRenderPacket(metadata *nap.PlotMetadata, origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame) (*OrdinaryEffectDraw, error) {
	if err := ordinaryRenderPacketOrigin(origin, root); err != nil {
		return nil, err
	}
	if metadata == nil || metadata.CurrentTree != origin.Tree() {
		return nil, errors.New("Plot contour packet requires its exact physical metadata tree")
	}
	if _, err := metadata.CurrentBounds(); err != nil {
		return nil, err
	}
	draw, _, err := capturePreparedOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, false, metadata)
	return draw, err
}

func CapturePreparedProjectedCommonContourRenderPacket(completed *nap.CurrentCompletedContourProjection, origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame) (*OrdinaryEffectDraw, error) {
	if completed == nil {
		return nil, errors.New("projected common packet lacks completed physical projection")
	}
	draw, _, err := captureOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, false, nil, nap.CurrentCullProjection{}, completed)
	return draw, err
}

func CaptureCulledProjectedCommonContourRenderPacket(completed *nap.CurrentCompletedContourProjection, origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, projection nap.CurrentCullProjection) (*OrdinaryEffectDraw, error) {
	if completed == nil || projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("projected common packet needs completed projection and nonempty Cull")
	}
	draw, _, err := captureOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, false, nil, projection, completed)
	return draw, err
}

var ordinaryKnownLegacyFamily = errors.New("ordinary DRAW reached a known legacy family")

func CaptureCulledOrdinaryRigidRenderPacket(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, projection nap.CurrentCullProjection) (*OrdinaryEffectDraw, error) {
	if projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("ordinary cull packet needs a completed nonempty output")
	}
	draw, _, err := captureOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, false, nil, projection, nil)
	return draw, err
}

func CaptureCulledOrdinaryEffectDrawForCamera(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, process *ParticleProcess, projection nap.CurrentCullProjection) (*OrdinaryEffectDraw, error) {
	if projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("ordinary cull DRAW needs a completed nonempty output")
	}
	draw, family, err := captureOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, true, nil, projection, nil)
	if err != nil {
		return nil, err
	}
	if draw != nil {
		return draw, nil
	}
	if family == 0 {
		return nil, errors.New("ordinary cull DRAW has no reached representation")
	}

	return captureOrdinaryEffectSnapshot(origin, root, source, class, key, flag, process, projection)
}

func ordinaryCullEffectView(origin *nap.CurrentImport, root int, source string, camera WorldFrame, projection nap.CurrentCullProjection) (nap.CurrentView, error) {
	if err := projection.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
		return nap.CurrentView{}, err
	}
	first, err := projection.Row(0)
	if err != nil || first.View.Root != root || origin.SourceModelPath() != source {
		return nap.CurrentView{}, errors.New("ordinary cull DRAW lost its actual root/source")
	}
	return origin.View(root, -1)
}

func capturePreparedOrdinaryRenderPacket(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, routeFamilies bool, plot *nap.PlotMetadata) (*OrdinaryEffectDraw, nap.CurrentRigidDrawClass, error) {
	return captureOrdinaryRenderPacket(origin, root, source, class, key, flag, camera, routeFamilies, plot, nap.CurrentCullProjection{}, nil)
}

func captureOrdinaryRenderPacket(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, routeFamilies bool, plot *nap.PlotMetadata, projection nap.CurrentCullProjection, projected *nap.CurrentCompletedContourProjection) (result *OrdinaryEffectDraw, legacy nap.CurrentRigidDrawClass, err error) {
	builder, err := newOrdinaryRenderPacketCapture(origin, root, source, class, key, flag, camera, routeFamilies, plot, projection)
	if err != nil {
		return nil, 0, err
	}
	builder.projected = projected
	tree, packet := builder.tree, builder.draw.Packet
	defer func() {
		if !projection.IsZero() && result != nil && err == nil {
			if finishErr := tree.CompleteCullPacket(projection); finishErr != nil {
				result, legacy, err = nil, 0, finishErr
			}
		}
	}()
	var legacyFamily nap.CurrentRigidDrawClass
	capture := func(item nap.CurrentDrawObject) error {
		_, family, err := builder.capture(item)
		if err != nil {
			return err
		}
		if family != 0 {
			legacyFamily = family
			return ordinaryKnownLegacyFamily
		}
		return nil
	}
	if projection.IsZero() {
		packet.tail = tree.VisitCurrentDrawObjects(root, capture)
	} else {
		for index := 0; index < projection.Len(); index++ {
			item, rowErr := projection.Row(index)
			if rowErr != nil {
				packet.tail = rowErr
				break
			}
			if packet.tail = capture(item); packet.tail != nil {
				break
			}
		}
	}
	if legacyFamily != 0 {
		if packet.tail != ordinaryKnownLegacyFamily {
			return nil, 0, errors.Join(packet.tail, errors.New("ordinary family cursor did not stop at its reached boundary"))
		}
		return nil, legacyFamily, nil
	}
	return builder.draw, 0, nil
}

type ordinaryRenderPacketCapture struct {
	tree          *nap.CurrentTree
	draw          *OrdinaryEffectDraw
	routeFamilies bool
	plot          *nap.PlotMetadata
	projected     *nap.CurrentCompletedContourProjection
	eye           nap.NIFVec3
	basis         nap.NIFMatrix3Raw
}

func newOrdinaryRenderPacketCapture(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, camera WorldFrame, routeFamilies bool, plot *nap.PlotMetadata, projection nap.CurrentCullProjection) (*ordinaryRenderPacketCapture, error) {
	if err := ordinaryRenderPacketOrigin(origin, root); err != nil {
		return nil, err
	}
	tree := origin.Tree()
	var view nap.CurrentView
	var err error
	if projection.IsZero() {
		view, err = origin.View(root, -1)
	} else if routeFamilies {
		view, err = ordinaryCullEffectView(origin, root, source, camera, projection)
	} else {
		view, err = ordinaryCullPacketView(origin, root, source, camera, projection)
	}
	if err != nil {
		return nil, err
	}
	world, err := tree.World(root)
	if err != nil {
		return nil, err
	}
	packet := &OrdinaryRenderPacket{identity: origin.Identity(), rootView: view, source: source, camera: camera, cull: projection}
	eye, basis := ordinaryRenderPacketCamera(camera)
	return &ordinaryRenderPacketCapture{tree: tree, routeFamilies: routeFamilies, plot: plot, eye: eye, basis: basis,
		draw: &OrdinaryEffectDraw{Identity: origin.Identity(), RenderClass: class, SourceKey: key,
			DrawFlag: flag, ModelWorld: world, Packet: packet}}, nil
}

func newGeneratedOrdinaryRenderPacketCapture(
	rootRef nap.CurrentAVReference, identity GeneratedModelRootIdentity,
	class, key int32, flag bool, camera WorldFrame, projection nap.CurrentCullProjection,
) (*ordinaryRenderPacketCapture, error) {
	if err := identity.Validate(); err != nil {
		return nil, err
	}
	tree, root, err := rootRef.Resolve()
	if err != nil {
		return nil, err
	}
	if root != identity.Root {
		return nil, errors.New("generated ordinary DRAW changed its existing owner root")
	}
	if err := projection.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
		return nil, err
	}
	first, err := projection.Row(0)
	if err != nil || first.View.Root != root {
		return nil, errors.New("generated ordinary DRAW lost its completed model root")
	}
	world, err := tree.World(root)
	if err != nil {
		return nil, err
	}
	packet := &OrdinaryRenderPacket{
		generatedRoot: identity, rootView: nap.CurrentView{Import: -1, Space: -1, Root: root},
		camera: camera, cull: projection,
	}
	eye, basis := ordinaryRenderPacketCamera(camera)
	return &ordinaryRenderPacketCapture{
		tree: tree, routeFamilies: true, eye: eye, basis: basis,
		draw: &OrdinaryEffectDraw{
			GeneratedRoot: identity, RenderClass: class, SourceKey: key,
			DrawFlag: flag, ModelWorld: world, Packet: packet,
		},
	}, nil
}

func ordinaryRenderPacketCamera(camera WorldFrame) (nap.NIFVec3, nap.NIFMatrix3Raw) {
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	return eye, basis
}

func (b *ordinaryRenderPacketCapture) capture(item nap.CurrentDrawObject) (nap.CurrentOrdinaryShaderRoleRow, nap.CurrentRigidDrawClass, error) {
	tree, packet, routeFamilies, plot, eye, basis := b.tree, b.draw.Packet, b.routeFamilies, b.plot, b.eye, b.basis

	if item.View.Import == -1 && plot == nil && b.projected == nil {
		row, err := tree.CaptureCurrentGeneratedGeometryDraw(item, eye, basis)
		if err != nil {
			packet.failedItem, packet.hasFailedItem = item, true
			return nap.CurrentOrdinaryShaderRoleRow{}, 0, err
		}
		packet.rows = append(packet.rows, ordinaryRenderRow{generated: row})
		return nap.CurrentOrdinaryShaderRoleRow{Generated: row}, 0, nil
	}
	commonContour, plotContour := false, false
	if routeFamilies || plot != nil || b.projected != nil {
		family, err := tree.ClassifyCurrentRigidDraw(item)
		if err != nil {
			packet.failedItem, packet.hasFailedItem = item, true
			return nap.CurrentOrdinaryShaderRoleRow{}, 0, err
		}
		if b.projected != nil && family != nap.CurrentRigidDrawSource && family != nap.CurrentRigidDrawCommonContour {
			packet.failedItem, packet.hasFailedItem = item, true
			return nap.CurrentOrdinaryShaderRoleRow{}, 0, &nap.UnsupportedCurrent{Operation: "projected common packet reached another physical draw family"}
		}
		switch family {
		case nap.CurrentRigidDrawSource:

		case nap.CurrentRigidDrawLegacyParticles:
			if plot != nil {
				packet.failedItem, packet.hasFailedItem = item, true
				return nap.CurrentOrdinaryShaderRoleRow{}, 0, &nap.UnsupportedCurrent{Operation: "Plot contour packet reached an unqualified physical draw family"}
			}
			row, err := tree.CaptureCurrentLegacyParticleDraw(item)
			if err != nil {
				packet.failedItem, packet.hasFailedItem = item, true
				return nap.CurrentOrdinaryShaderRoleRow{}, 0, err
			}
			packet.rows = append(packet.rows, ordinaryRenderRow{legacyParticle: row})
			return nap.CurrentOrdinaryShaderRoleRow{LegacyParticle: row}, 0, nil
		case nap.CurrentRigidDrawParticles:
			if plot != nil {
				packet.failedItem, packet.hasFailedItem = item, true
				return nap.CurrentOrdinaryShaderRoleRow{}, 0, &nap.UnsupportedCurrent{Operation: "Plot contour packet reached an unqualified physical draw family"}
			}
			row, err := tree.CaptureCurrentParticleDraw(item)
			if err != nil {
				packet.failedItem, packet.hasFailedItem = item, true
				return nap.CurrentOrdinaryShaderRoleRow{}, 0, err
			}
			packet.rows = append(packet.rows, ordinaryRenderRow{particle: row})
			return nap.CurrentOrdinaryShaderRoleRow{Particle: row}, 0, nil
		case nap.CurrentRigidDrawCommonContour:
			commonContour = true
		case nap.CurrentRigidDrawGenerated:
			if plot != nil {
				plotContour = true
			} else {
				return nap.CurrentOrdinaryShaderRoleRow{}, family, nil
			}
		case nap.CurrentRigidDrawDefaultSkin, nap.CurrentRigidDrawSkin, nap.CurrentRigidDrawNamed:
			if plot != nil {
				packet.failedItem, packet.hasFailedItem = item, true
				return nap.CurrentOrdinaryShaderRoleRow{}, 0, &nap.UnsupportedCurrent{Operation: "Plot contour packet reached an unqualified physical draw family"}
			}
			return nap.CurrentOrdinaryShaderRoleRow{}, family, nil
		default:
			packet.failedItem, packet.hasFailedItem = item, true
			return nap.CurrentOrdinaryShaderRoleRow{}, 0, errors.New("ordinary DRAW has no classified physical projection family")
		}
	}
	var row *nap.CurrentRigidDrawObservation
	var err error
	if commonContour && b.projected != nil {
		row, err = tree.CaptureCurrentProjectedCommonContourDraw(b.projected, item, eye, basis)
	} else if commonContour {
		row, err = tree.CaptureCurrentCommonContourDraw(item, eye, basis)
	} else if plotContour {
		row, err = plot.CaptureCurrentPlotContourDraw(item, eye, basis)
	} else {
		row, err = tree.CaptureCurrentRigidDraw(item, eye, basis)
	}
	if err != nil {
		packet.failedItem, packet.hasFailedItem = item, true
		return nap.CurrentOrdinaryShaderRoleRow{}, 0, err
	}
	packet.rows = append(packet.rows, ordinaryRenderRow{rigid: row})
	return nap.CurrentOrdinaryShaderRoleRow{Rigid: row}, 0, nil
}

func ordinaryRenderPacketOrigin(origin *nap.CurrentImport, root int) error {
	if origin == nil || origin.Tree() == nil || origin.Identity().IsNull() || root < 0 || root != origin.Root() {
		return errors.New("ordinary packet DRAW lacks its physical CURRENT import/root")
	}
	return nil
}
