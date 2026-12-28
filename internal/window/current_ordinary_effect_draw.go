//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) currentOrdinaryEffectFigure(id nap.CurrentImportIdentity, incarnation uint32) (*spatialFigure, error) {
	return l.currentOrdinaryFigure(figureKey{effect: id}, incarnation)
}

func (l *Land) currentOrdinaryFigure(key figureKey, incarnation uint32) (*spatialFigure, error) {
	if incarnation != l.unitFrameIncarnation || l.units == nil {
		return nil, errors.New("ordinary figure lacks its physical CURRENT/WORLD lifetime")
	}
	if key.effect.IsNull() == key.generatedEffect.IsZero() || key != (figureKey{effect: key.effect, generatedEffect: key.generatedEffect}) {
		return nil, errors.New("ordinary figure lacks one unmixed physical root identity")
	}
	if !key.generatedEffect.IsZero() {
		if err := key.generatedEffect.Validate(); err != nil {
			return nil, err
		}
	}
	f := l.units.figures[key]
	if f != nil && (f.current == nil || f.current.incarnation != incarnation) {
		f.release(l.window, true)
		delete(l.units.figures, key)
		f = nil
	}
	if f == nil {
		f = &spatialFigure{current: &currentUnitFigure{incarnation: incarnation, mapCaption: key.generatedEffect.Namespace == presentation.GeneratedModelMapSign}}
		f.report.OrdinaryEffect = true
		l.units.figures[key] = f
	}
	f.kept = true
	return f, nil
}

type ordinaryLifetimes struct {
	roots   map[figureKey]bool
	symbols *presentation.OrdinaryRootSet
}

func (l ordinaryLifetimes) has(key figureKey) bool {
	return l.roots[key] || key == (figureKey{effect: key.effect}) && l.symbols.Has(key.effect)
}
func (l ordinaryLifetimes) count() int { return len(l.roots) + l.symbols.Len() }

func currentOrdinaryEffectLifetimes(census presentation.OrdinaryEffectLifetimes) (ordinaryLifetimes, error) {
	return indexOrdinaryEffectLifetimes(census, make(map[figureKey]bool, len(census.Roots)+len(census.GeneratedRoots)))
}

func indexOrdinaryEffectLifetimes(census presentation.OrdinaryEffectLifetimes, live map[figureKey]bool) (ordinaryLifetimes, error) {
	for _, id := range census.Roots {
		if id.IsNull() {
			return ordinaryLifetimes{}, errors.New("ordinary lifetime census contains an unconstructed identity")
		}
		live[figureKey{effect: id}] = true
	}
	for _, id := range census.GeneratedRoots {
		if err := id.Validate(); err != nil {
			return ordinaryLifetimes{}, err
		}
		live[figureKey{generatedEffect: id}] = true
	}
	return ordinaryLifetimes{live, census.Symbols}, nil
}

func (l *Land) retireCurrentOrdinaryEffects(live ordinaryLifetimes, complete bool, incarnation uint32) {
	if !complete {
		return
	}
	for key, f := range l.units.figures {
		if !key.ordinaryEffect() {
			continue
		}
		if !live.has(key) || f.current == nil || f.current.incarnation != incarnation {
			f.release(l.window, true)
			delete(l.units.figures, key)
		}
	}
}

func (l *Land) appendCurrentOrdinaryEffect(pass *currentUnitDrawPass, draw *presentation.OrdinaryEffectDraw, camera presentation.WorldFrame, shift vec3, plotSize float32) (bool, error) {
	if pass == nil || !pass.report.OrdinaryEffect {
		return false, errors.New("ordinary DRAW lacks its typed physical figure cursor")
	}
	if err := draw.Validate(); err != nil {
		return false, err
	}
	pass.canonicalSun = draw.CanonicalSun
	pass.deferAlpha = !draw.DrawFlag
	if packet := draw.Packet; packet != nil {
		if packet.Camera() != camera || pass.prepareTexture != nil {
			return false, errors.New("ordinary packet lost its exact immutable camera or selected a retained owner callback")
		}
		var sun currentPacketSun
		for index := 0; index < packet.Len(); index++ {
			previousPartial := pass.report.PartialSource
			rigid, skin, named := packet.OrderedRow(index)
			legacy := packet.LegacyParticleRow(index)
			particle := packet.ParticleRow(index)
			namedRigid := packet.NamedRigidRow(index)
			generated := packet.GeneratedGeometryRow(index)
			if rigid == nil {
				sun = currentPacketSun{}
			}
			var drawErr, hideErr error
			switch {
			case rigid != nil && skin == nil && named == nil && legacy == nil && particle == nil && namedRigid == nil && generated == nil:
				drawErr, hideErr = l.appendOrderedRigidRow(pass, rigid, draw.RenderClass, shift, plotSize, &sun)
			case legacy != nil && rigid == nil && skin == nil && named == nil && particle == nil && namedRigid == nil && generated == nil:
				drawErr, hideErr = l.appendCurrentLegacyParticlePacketRow(pass, legacy, draw.RenderClass, camera, shift, plotSize)
			case particle != nil && rigid == nil && skin == nil && named == nil && legacy == nil && namedRigid == nil && generated == nil:
				drawErr, hideErr = l.appendCurrentParticlePacketRow(pass, particle, draw.RenderClass, camera, shift, plotSize)
			case namedRigid != nil && rigid == nil && skin == nil && named == nil && legacy == nil && particle == nil && generated == nil:
				drawErr, hideErr = l.appendCurrentSymbolPacketRow(pass, namedRigid, draw.RenderClass, shift, plotSize)
			case generated != nil && rigid == nil && skin == nil && named == nil && legacy == nil && particle == nil && namedRigid == nil:
				if pass.target != nil {
					return false, errors.New("ordinary generated row requires the map figure cursor")
				}
				_, _, context, err := pass.rigidPartContext(l, plotSize, shift)
				if err != nil {
					return false, err
				}
				context.deferAlpha = pass.deferAlpha
				context.rigidPartial = &pass.report.PartialSource
				if pass.attempt != nil && pass.attempt.captureOrdinaryTextures {
					context.attempt = pass.attempt
				}
				drawErr, hideErr = context.appendCurrentGeneratedGeometryRow(pass, generated, draw.RenderClass)
			default:
				return false, errors.New("ordinary packet reached an unqualified or ambiguous physical row")
			}
			pass.report.PartialSource.recordOrdinarySource(previousPartial, draw, index)
			if hideErr != nil {
				return false, errors.Join(drawErr, hideErr)
			}
			if drawErr = l.window.isolateRefusedShape(packetRowItem(packet, index), drawErr); drawErr != nil {
				return currentRigidPacketFailure(pass, drawErr)
			}
		}
		if err := packet.TailError(); err != nil {
			return currentRigidPacketFailure(pass, err)
		}
		return true, nil
	}
	tree := draw.View.Tree
	var err error
	if draw.View.Cull.IsZero() {
		err = tree.VisitCurrentDrawObjects(draw.View.View.Root, func(item nap.CurrentDrawObject) error {
			return l.window.isolateRefusedShape(item, l.appendCurrentOrdinaryDrawObject(pass, tree, item, draw.RenderClass, camera, shift, plotSize))
		})
	} else {
		if pass.prepareTexture != nil {
			return false, errors.New("ordinary Cull snapshot selected a retained owner callback")
		}
		if err = draw.View.Cull.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
			return false, err
		}
		err = currentOrdinaryCullRows(draw.View, func(item nap.CurrentDrawObject, span nap.CurrentCullProjection) error {
			return l.window.isolateRefusedShape(item, l.appendCurrentOrdinaryDrawObjectSpan(pass, tree, item, span, draw.RenderClass, camera, shift, plotSize))
		})
	}
	if err != nil {
		return parentDrawFailure(pass, err)
	}
	return true, nil
}

func currentOrdinaryCullRows(view presentation.UnitCurrentView, visit func(nap.CurrentDrawObject, nap.CurrentCullProjection) error) error {
	if view.Tree == nil || view.Cull.IsZero() || view.Cull.Len() == 0 || view.View.Space != -1 || view.View.Root < 0 {
		return errors.New("ordinary Cull DRAW lacks its nonempty retained world-space output")
	}
	return currentCullRows(view.Tree, view.View.Root, view.View.Space, view.Cull, visit)
}

func currentCullRows(tree *nap.CurrentTree, root, space int, cull nap.CurrentCullProjection, visit func(nap.CurrentDrawObject, nap.CurrentCullProjection) error) error {
	if tree == nil || cull.IsZero() || root < 0 || space != -1 || visit == nil {
		return errors.New("CURRENT Cull DRAW lacks its physical tree/root/output")
	}
	for index := 0; index < cull.Len(); index++ {
		item, err := cull.Row(index)
		if err != nil {
			return err
		}
		if item.View.Root != root || item.View.Space != space {
			return errors.New("ordinary Cull row changed its physical root namespace")
		}
		if err := tree.CheckCullDrawOccurrence(item); err != nil {
			return err
		}
		span, err := cull.Slice(index, index+1)
		if err != nil {
			return err
		}
		if err := visit(item, span); err != nil {
			return err
		}
	}
	return nil
}

func (l *Land) appendCurrentOrdinaryDrawObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, class int32, camera presentation.WorldFrame, shift vec3, plotSize float32) error {
	return l.appendCurrentOrdinaryDrawObjectSpan(pass, tree, item, nap.CurrentCullProjection{}, class, camera, shift, plotSize)
}

func (l *Land) appendCurrentOrdinaryDrawObjectSpan(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, span nap.CurrentCullProjection, class int32, camera presentation.WorldFrame, shift vec3, plotSize float32) error {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || tree == nil {
		return errors.New("ordinary draw object lacks its retained figure/CURRENT")
	}
	if item.Particle {
		return l.appendCurrentOrdinaryParticleObject(pass, tree, item, class, camera, shift, plotSize)
	}
	if item.LegacyParticle {
		return &nap.UnsupportedCurrent{Operation: "legacy particle DRAW requires its frozen physical packet observation"}
	}
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	pass.mapCamera = camera
	context := l.currentDrawContext(plotSize, shift)
	context.deferAlpha = pass.deferAlpha
	context.plotFog = pass.plotFog
	return context.appendCurrentOrdinaryGeometryObjectSpan(pass, tree, item, span, class, eye, basis)
}

func (l *Land) appendCurrentRigidPart(pass *currentUnitDrawPass, item nap.CurrentDrawObject, shape *nap.RestShape, bind func(*nap.RestShape, *spatialPart) (cachedTexture, error)) error {
	return l.window.appendCurrentRigidPart(pass, item, shape, bind)
}

func (l *Land) appendCurrentRigidAllocatedPart(pass *currentUnitDrawPass, item nap.CurrentDrawObject, value *nap.RestShape, allocation *nap.CurrentGeometryAllocation, bind func(*nap.RestShape, *spatialPart) (cachedTexture, error)) error {
	return l.window.appendCurrentRigidAllocatedPart(pass, item, value, allocation, bind)
}

func (l *Land) appendCurrentRigidPacketRow(pass *currentUnitDrawPass, row *nap.CurrentRigidDrawObservation, class int32, shift vec3, plotSize float32) (drawErr, hideErr error) {
	return l.appendOrderedRigidRow(pass, row, class, shift, plotSize, nil)
}

func (l *Land) appendOrderedRigidRow(pass *currentUnitDrawPass, row *nap.CurrentRigidDrawObservation, class int32, shift vec3, plotSize float32, sun *currentPacketSun) (drawErr, hideErr error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || row == nil {
		return errors.New("ordinary packet row lacks its retained physical figure"), nil
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err, nil
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err, nil
	}
	if err := borrow.Admit(); err != nil {
		return err, nil
	}
	item, shape := row.Occurrence(), row.Shape()
	var inputs currentRigidDrawOperands = row
	if row.IsCommonContour() || row.IsPlotContour() || row.IsProjectedCommonContour() {
		inputs = currentContourRigidOperands{CurrentRigidDrawObservation: row, window: l.window}
	}
	_, _, context, err := pass.rigidPartContext(l, plotSize, shift)
	if err != nil {
		return err, nil
	}
	context.deferAlpha = pass.deferAlpha
	context.plotFog = pass.plotFog
	if pass.attempt != nil && pass.attempt.captureOrdinaryTextures {
		context.attempt = pass.attempt
	}
	previousPartial := pass.report.PartialSource
	context.rigidPartial = &pass.report.PartialSource
	context.lightDraw = context.borrowCurrentLightRow(row, borrow)
	context.packetSun = sun
	bind := func(value *nap.RestShape, part *spatialPart) (cachedTexture, error) {
		texture, err := context.bindCurrentRigidProfileOperands(inputs, nil, value, item.Source, part, class, false, false, false, nil, pass.canonicalSun)
		if err != nil {

			if part.node != nil {
				hide := scene{w: l.window}
				hide.set(part.node, "set_visible", false)
				hideErr = hide.err
			}
			if hideErr == nil {
				part.visible = false
			}
		}
		return texture, err
	}
	if row.IsCommonContour() || row.IsPlotContour() || row.IsProjectedCommonContour() {
		drawErr = l.appendCurrentContourType1Part(pass, row, &shape, bind)
	} else {
		drawErr = l.appendCurrentRigidPart(pass, item, &shape, bind)
	}
	pass.report.PartialSource.recordOccurrence(previousPartial, pass.figure.current.incarnation, pass.frame, item)
	return drawErr, hideErr
}

func (p *UnitFigurePartialSource) recordOccurrence(previous *UnitFigurePartialSource, incarnation uint32, frame uint64, item nap.CurrentDrawObject) {
	if p == nil || p == previous {
		return
	}
	p.Incarnation, p.Frame = incarnation, frame
	p.OccurrenceView, p.OccurrenceObject, p.OccurrenceSource = item.View, item.Object, item.Source
}

func (p *UnitFigurePartialSource) recordOrdinarySource(previous *UnitFigurePartialSource, draw *presentation.OrdinaryEffectDraw, index int) {
	if p == nil || p == previous {
		return
	}
	p.PacketRow, p.PacketRowKnown = index, true
	p.OrdinaryEffect = true
	p.RootView, p.RootSource = draw.RootView(), draw.Source()
	p.GeneratedRoot = draw.GeneratedRoot
	p.SourceKey, p.RenderClass = draw.SourceKey, draw.RenderClass
	if !draw.Identity.IsNull() {

		p.ImportIdentity = fmt.Sprintf("%#v", draw.Identity)
	}
}

func currentRigidPacketFailure(pass *currentUnitDrawPass, err error) (bool, error) {
	if !currentRefusal(err) {
		return false, err
	}
	pass.report.Partial = append(pass.report.Partial, err.Error())
	return false, nil
}

func (l *Land) bindCurrentOrdinaryRigid(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, source string, part *spatialPart, class int32, plotSize float32, shift vec3) (cachedTexture, error) {
	return l.bindCurrentRigid(tree, pose, shape, source, part, class, plotSize, shift, false)
}

func (l *Land) bindCurrentRigid(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, source string, part *spatialPart, class int32, plotSize float32, shift vec3, unit bool) (cachedTexture, error) {
	return l.bindCurrentRigidProfile(tree, pose, shape, source, part, class, plotSize, shift, unit, false)
}

func (l *Land) bindCurrentRigidProfile(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, source string, part *spatialPart, class int32, plotSize float32, shift vec3, unit, flag bool) (cachedTexture, error) {
	return l.bindCurrentRigidProfileRows(tree, pose, shape, source, part, class, plotSize, shift, unit, flag, false, nil, nap.CurrentEffectProvenance{})
}

func (l *Land) bindCurrentRigidProfileRows(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, source string, part *spatialPart, class int32, plotSize float32, shift vec3, unit, flag, retainedBase bool, prepareTexture func() error, canonicalSun nap.CurrentEffectProvenance) (tex cachedTexture, err error) {
	return l.bindCurrentRigidProfileOperands(currentRigidTreeOperands{tree: tree, pose: pose, object: int(shape.Object)}, tree, shape, source, part, class, plotSize, shift, unit, flag, retainedBase, prepareTexture, canonicalSun)
}

func (l *Land) bindCurrentRigidProfileOperands(inputs currentRigidDrawOperands, tree *nap.CurrentTree, shape *nap.RestShape, source string, part *spatialPart, class int32, plotSize float32, shift vec3, unit, flag, retainedBase bool, prepareTexture func() error, canonicalSun nap.CurrentEffectProvenance) (tex cachedTexture, err error) {
	return l.currentDrawContext(plotSize, shift).bindCurrentRigidProfileOperands(inputs, tree, shape, source, part, class, unit, flag, retainedBase, prepareTexture, canonicalSun)
}

func currentOrdinarySun(tree *nap.CurrentTree, object int, expected nap.CurrentEffectProvenance) (nap.CurrentBoundLight, error) {
	return currentOrdinarySunOperands(currentRigidTreeOperands{tree: tree, object: object}, expected)
}
