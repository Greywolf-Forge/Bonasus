//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"time"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (c currentUnitCensus) currentWaterUnitBody(caster presentation.WaterCaster) (*presentation.UnitCurrentBody, presentation.UnitCurrentMember, error) {
	publication := c.publication
	var member presentation.UnitCurrentMember
	if publication == nil || publication.Frame.Incarnation == 0 || publication.Frame.Ordinal == 0 ||
		caster.Kind != presentation.WaterUnitSub || caster.Serial == 0 || caster.Generation == 0 || caster.MemberOrdinal < 0 {
		return nil, member, errors.New("Water Unit has no physical publication/member identity")
	}
	found := c.body(caster.Serial)
	if found == nil {
		return nil, member, errors.New("Water Unit is absent from the physical lifetime census")
	}
	if found.Serial != caster.Serial || found.Generation != caster.Generation || !currentBodyInFrame(found, &publication.Frame, nil) {
		return nil, member, errors.New("Water Unit differs from its unique same-publication body")
	}
	present := false
	for _, row := range found.Members {
		if row.Ordinal != caster.MemberOrdinal {
			continue
		}
		if present {
			return nil, member, errors.New("Water Unit repeats its physical member ordinal")
		}
		member, present = row, true
	}
	if !present {
		return nil, member, errors.New("Water Unit member is absent from its physical body")
	}
	return found, member, nil
}

func (l *Land) currentWaterUnitFigure(publication *presentation.UnitFramePublication, caster presentation.WaterCaster) (*presentation.UnitCurrentBody, *spatialFigure, error) {
	if l == nil || l.units == nil || publication == nil || l.appliedUnits.publication != publication ||
		l.unitFrameIncarnation != publication.Frame.Incarnation || l.unitFrameOrdinal != publication.Frame.Ordinal {
		return nil, nil, errors.New("Water Unit has no exact applied Window publication owner")
	}
	return l.waterUnitFigure(l.appliedUnits, caster)
}

func (l *Land) waterUnitFigure(census currentUnitCensus, caster presentation.WaterCaster) (*presentation.UnitCurrentBody, *spatialFigure, error) {
	body, member, err := census.currentWaterUnitBody(caster)
	if err != nil {
		return nil, nil, err
	}
	figure, err := l.currentFigure(body, member)
	return body, figure, err
}

func currentWaterRoleImage(selection *presentation.WaterSelection) (*presentation.WaterSelectionImage, error) {
	if selection == nil || len(selection.Images) != 1 || selection.Images[0].Slot.X != 0 || selection.Images[0].Slot.Y != 0 {
		return nil, &nap.UnsupportedCurrent{Operation: "Water target receiver retains the single unwrapped actual role-camera profile"}
	}
	expected := selection.View.Camera
	expected.Eye[0], expected.Eye[1] = float64(float32(expected.Eye[0])), float64(float32(expected.Eye[1]))
	if selection.Images[0].Camera != expected {
		return nil, &nap.UnsupportedCurrent{Operation: "Water role image differs from its exact reached XY stores or other camera operands"}
	}
	return &selection.Images[0], nil
}

type currentWaterRolePacket struct {
	early           *SourceFrameV2
	imageRanges     []currentWaterImageRange
	groundSubmitted bool

	filteredFor *fullWaterMaterial
	publication *presentation.UnitFramePublication
	selection   *presentation.WaterSelection
	target      *waterTarget
	group       privateImageGroupState
	clear       sourceRendererClearSnapshot
	hold        *sourceRendererGroupHold
	operations  []currentSourceNativeOperation
	halfTiles   []currentSourceNativeInstance
	diffuse     []currentSourceNativeInstance
}

func (l *Land) lowerCurrentWaterRole(publication *presentation.UnitFramePublication, selection *presentation.WaterSelection, target *waterTarget) (packet currentWaterRolePacket, err error) {
	return l.lowerCurrentWaterRoleForFrame(publication, selection, target, nil, nil)
}

func (l *Land) waterRoleContext(publication *presentation.UnitFramePublication, selection *presentation.WaterSelection, target *waterTarget, frame *SourceFrameV2) (currentDrawContext, error) {
	_, err := currentWaterDrawIndex(publication, selection)
	if err != nil {
		return currentDrawContext{}, err
	}

	w := l.window
	if err = w.check(); err != nil {
		return currentDrawContext{}, err
	}
	r := w.sourceRendererFrameBinding
	if r == nil || r.window != w || r.retired {
		return currentDrawContext{}, errors.New("Water cold draw has no existing Window frame lifetime owner")
	}
	if err = r.current(); err != nil {
		return currentDrawContext{}, err
	}
	physical, err := r.native.observeSourceRenderWindow()
	if err != nil {
		return currentDrawContext{}, err
	}
	if !physical.known || physical.identity != r.identity || physical.physicalScopeActive ||
		physical.selectedGroup != 0 || r.frame != nil || r.entered() ||
		r.groupActive || !r.groupKnown || r.initializer != nil || r.unframed != nil {
		return currentDrawContext{}, &nap.UnsupportedCurrent{Operation: "Water cold target binding must precede the actual source frame; bind_instance is not legal inside its active scope"}
	}
	if frame != nil {
		if err = r.validateEarlyAt(l, frame, physical, 0); err != nil {
			return currentDrawContext{}, err
		}
	} else if r.early != nil || r.earlyPending != nil || w.normalCallbackV2 {
		return currentDrawContext{}, errors.New("Water legacy lowering cannot borrow an early V2 frame")
	}
	return w.currentWaterDrawContext(target)
}

func (l *Land) lowerCurrentWaterRoleForFrame(publication *presentation.UnitFramePublication, selection *presentation.WaterSelection, target *waterTarget, frame *SourceFrameV2, stage *waterRoleSlice) (packet currentWaterRolePacket, err error) {
	w := l.window
	context, err := l.waterRoleContext(publication, selection, target, frame)
	if err != nil {
		return packet, err
	}
	census := l.appliedUnits
	resume := stage != nil && stage.passes != nil
	if stage != nil {
		job := stage.job
		if !job.borrowed || !job.rotated || !job.batched || job.census.publication != publication ||
			l.unitFrameIncarnation != publication.Frame.Incarnation || l.unitFrameOrdinal+1 != publication.Frame.Ordinal || !w.residentRaster || frame != nil {
			return packet, errors.New("Water preparation lost its consecutive hidden Unit submission")
		}
		census = job.census
	}
	if resume {
		prior := stage.prefix
		live, e := w.observeWaterGroup(target)
		if e != nil {
			return packet, e
		}
		if prior.publication != publication || prior.selection != selection || prior.target != target ||
			prior.hold != nil || prior.early != nil || prior.filteredFor != nil || live != prior.group || live.selected || live.normalMode != 0 {
			return packet, errors.New("Water preparation changed its unfinished role")
		}
		packet = *prior
	} else {
		packet = currentWaterRolePacket{early: frame, publication: publication, selection: selection, target: target, imageRanges: make([]currentWaterImageRange, len(selection.Images))}
	}
	hold, err := retainSourceRendererGroup(target)
	if err != nil {
		return currentWaterRolePacket{}, err
	}
	packet.hold = hold
	defer func() {
		if err != nil {
			err = errors.Join(err, w.retireSourceRendererGroupHold(hold))
			packet = currentWaterRolePacket{}
		}
	}()
	clip := currentSourcePrimitiveClip{plane: selection.View.ClipPlane}
	if err = clip.validate(); err != nil {
		return packet, err
	}
	context.sourceClip = &clip
	if err = w.applyWaterRoleCamera(target, selection.View.Camera); err != nil {
		return packet, err
	}

	if err = w.beginWaterGroupObservation(); err != nil {
		return packet, err
	}
	defer w.endWaterGroupObservation()
	var passes map[*currentUnitFigure]*currentUnitDrawPass
	var startImage, startDraw int
	if resume {
		if err = stage.resume(&packet, context); err != nil {
			return packet, err
		}
		passes, startImage, startDraw = stage.passes, stage.image, stage.draw
	} else {

		if err = target.scene.hideDraws(); err != nil {
			return packet, err
		}
		if l.fullWater != nil && selection == publication.Refraction {
			if target != &l.fullWater.targets[1] || census.publication != publication {
				return packet, errors.New("Water refraction changed the applied owner")
			}
			if err = l.lowerWaterDiffuse(&packet, context); err != nil {
				return packet, err
			}
		}
		passes = make(map[*currentUnitFigure]*currentUnitDrawPass)
	}
	advanced := false
	for index := startImage; index < len(selection.Images); index++ {
		firstOperation := len(packet.operations)
		image := &selection.Images[index]
		if len(image.Draws) == 0 {
			continue
		}
		context.space, err = waterImageSpace(selection, image)
		if err != nil {
			return packet, err
		}
		for i := startDraw; i < len(image.Draws); i++ {
			if stage != nil && advanced && time.Now().After(stage.until) {
				packet.imageRanges[index].operations += len(packet.operations) - firstOperation
				stage.suspend(index, i, passes)
				packet.group, err = w.observeWaterGroup(target)
				return packet, err
			}
			advanced = true
			draw := image.Draws[i]
			caster := image.Casters[draw.Caster]
			if caster.Kind == presentation.WaterPlotParent {
				node, ownerErr := l.currentWaterPlotOwner(publication, caster)
				if ownerErr != nil {
					return packet, ownerErr
				}
				scope, scopeErr := selection.PlotScope(index, draw.Caster)
				if scopeErr != nil {
					return packet, scopeErr
				}
				if err = l.appendCurrentWaterPlot(&packet, passes, context, node, scope, draw.Plot); err != nil {
					return packet, err
				}
				continue
			}
			var body *presentation.UnitCurrentBody
			var figure *spatialFigure
			if stage != nil {
				body, figure, err = l.waterUnitFigure(census, caster)
			} else {
				body, figure, err = l.currentWaterUnitFigure(publication, caster)
			}
			if err != nil {
				return packet, err
			}
			pass, err := packet.borrowPass(passes, context, figure, UnitFigureReport{Serial: body.Serial, Member: caster.MemberOrdinal})
			if err != nil {
				return packet, err
			}
			if err = l.appendWaterUnit(&packet, pass, body, draw, image.Camera); err != nil {
				return packet, err
			}
		}
		packet.imageRanges[index].operations += len(packet.operations) - firstOperation
		startDraw = 0
	}
	for figure, draw := range target.scene.draws {
		pass := passes[figure]
		if pass == nil {
			if err = draw.release(); err != nil {
				return packet, err
			}
			continue
		}
		if err = draw.trim(pass.reached); err != nil {
			return packet, err
		}
	}
	if err = w.validatePrivateImageGroupTarget(target.initial.group, target.scene.node); err != nil {
		return packet, err
	}
	packet.group, err = w.observeWaterGroup(target)
	if err == nil && census.publication == publication {
		packet.filteredFor = l.fullWater
	}
	return packet, err
}

func (l *Land) appendWaterUnit(packet *currentWaterRolePacket, pass *currentUnitDrawPass, body *presentation.UnitCurrentBody, draw presentation.WaterCasterDraw, camera presentation.WorldFrame) error {
	if packet == nil || packet.target == nil || pass == nil || pass.target == nil || body == nil ||
		pass.target.target != &packet.target.scene || pass.target.borrow != pass.context.target {
		return errors.New("Water Unit lost its actual figure or target")
	}
	for _, segment := range draw.Unit {
		member := segment.Member
		pass.canonicalSun = member.ModelLight
		for i, view := range member.Views {
			first := pass.reached
			switch {
			case view.Generated != nil:
				if err := l.appendCurrentGeneratedTextured(pass, view, int32(member.RenderClass), camera, vec3{}, body.PlotSize); err != nil {
					return fmt.Errorf("Water Unit %q generated geometry: %w", view.Source, err)
				}
			case view.Packet != nil || view.Tree != nil && !view.Cull.IsZero():

				one := member
				one.Views = member.Views[i : i+1]
				complete, err := l.drawCurrentUnitMember(pass, body, one, camera, vec3{}, body.PlotSize)
				if err != nil {
					return fmt.Errorf("Water Unit %q: %w", view.Source, err)
				}
				if !complete {
					if n := len(pass.report.Partial); n > 0 {
						return &nap.UnsupportedCurrent{Operation: "Water Unit: " + pass.report.Partial[n-1]}
					}
					return &nap.UnsupportedCurrent{Operation: "Water Unit retained an incomplete material prefix"}
				}
			default:
				return &nap.UnsupportedCurrent{Operation: "Water Unit target lacks an imported or generated geometry projection"}
			}

			operation := currentSourceNativeOperation{occurrence: uint64(len(packet.operations))}
			if err := l.window.appendCurrentSourceParts(&operation, pass, first); err != nil {
				return err
			}
			packet.operations = append(packet.operations, operation)
		}
	}
	return nil
}

func (w *Window) admitCurrentWaterRolePacket(packet *currentWaterRolePacket, publication *presentation.UnitFramePublication) error {
	if packet == nil || packet.publication == nil || packet.publication != publication ||
		packet.target == nil || packet.hold == nil || packet.hold.released ||
		packet.hold.group != packet.target || packet.selection == nil {
		return errors.New("Water ordered draw lost its exact publication/physical group borrow")
	}
	if err := w.checkSynchronousRenderer(); err != nil {
		return err
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return err
	}
	f := r.frame
	if !r.waterNormalFrame() {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Water begin7 requires the reached enclosing SOURCE frame (+74=%d +78=%d); no frame is opened by a capture", r.normalState, r.offscreenState)}
	}
	if r.groupActive || !r.groupKnown || r.initializer != nil || r.unframed != nil || len(r.retiringHolds) != 0 {
		return errors.New("Water begin7 overlaps an active or unresolved shared +80/group owner")
	}
	if err := r.resolveScope(); err != nil {
		return err
	}
	if r.frame != f || !r.waterNormalFrame() || f.endSlot != nil || !f.last.active ||
		!f.last.beginCompleted || !f.last.contextMatches || f.last.endCalled ||
		f.last.selectedGroup != 0 || f.last.selectedImage != 0 || f.last.selectedRenderTarget != 0 {
		return errors.New("Water begin7 lost its exact entered native Window/token/recording")
	}
	group, err := w.observeWaterGroup(packet.target)
	if err != nil {
		return err
	}
	if group.window != r.identity.window || group.selected || group.normalMode != 0 ||
		group.target != packet.group.target || group.image != packet.group.image ||
		group.camera != packet.group.camera || group.scenario != packet.group.scenario {
		return errors.New("Water ordered draw changed its physical camera/scenario/target")
	}
	packet.clear, err = w.sourceRendererClear.snapshot()
	return err
}

func (packet *currentWaterRolePacket) borrowPass(passes map[*currentUnitFigure]*currentUnitDrawPass, context currentDrawContext, figure *spatialFigure, report UnitFigureReport) (*currentUnitDrawPass, error) {
	if pass := passes[figure.current]; pass != nil {
		if pass.figure != figure || pass.context.waterPlot != context.waterPlot || pass.context.target != context.target || pass.context.sourceClip != context.sourceClip {
			return nil, errors.New("Water occurrence changed the retained physical figure")
		}

		pass.context.space = context.space
		return pass, nil
	}
	execution, err := figure.current.targetDraw(&packet.target.scene)
	if err != nil {
		return nil, err
	}
	pass := &currentUnitDrawPass{figure: figure, target: execution, context: context, frame: packet.publication.Frame.Ordinal, report: report, sourceCapture: context.window.captureCurrentSourcePart}
	passes[figure.current] = pass
	return pass, nil
}

func (l *Land) appendCurrentWaterPlot(packet *currentWaterRolePacket, passes map[*currentUnitFigure]*currentUnitDrawPass, context currentDrawContext, node *plotNodes, scope presentation.WaterPlotScope, draw *presentation.WaterPlotDraw) error {
	if err := node.admitWaterPlot(scope, draw); err != nil {
		return err
	}
	if draw.RowCount() == 0 {
		return nil
	}
	f := &node.current.effects
	if f.current == nil {
		f.current = &currentUnitFigure{}
	}
	context.waterPlot = true
	pass, err := packet.borrowPass(passes, context, f, UnitFigureReport{})
	if err != nil {
		return err
	}
	light := draw.Lights()
	pass.unitLight, pass.mechLight, pass.canonicalSun = light.Unit, light.Mech, light.Sun.Provenance()
	first := pass.reached
	for i := 0; i < draw.RowCount(); i++ {
		rigid, skin, named := draw.OrderedRow(i)
		var item nap.CurrentDrawObject
		var body, hide error
		switch {
		case draw.Particle(i) != nil:
			particle := draw.Particle(i)
			item = particle.Occurrence()
			body, hide = context.appendCurrentParticlePacketRow(pass, particle, draw.RenderClass, func() ([3]float32, [3]float32) {
				return currentMapParticleAxes(&scope.Camera)
			})
		case draw.LegacyParticle(i) != nil:
			particle := draw.LegacyParticle(i)
			item = particle.Occurrence()
			body, hide = context.appendCurrentLegacyParticlePacketRow(pass, particle, draw.RenderClass, func() ([3]float32, [3]float32) {
				return currentMapParticleAxes(&scope.Camera)
			})
		case rigid != nil && skin == nil && named == nil:
			item = rigid.Occurrence()
			body, hide = l.appendCurrentRigidPacketRow(pass, rigid, draw.RenderClass, vec3{}, node.plotSize)
		case skin != nil && rigid == nil && named == nil:
			item = skin.Occurrence()
			body = l.appendCurrentWaterPlotDefaultSkin(pass, skin, draw.RenderClass)
		case named != nil && rigid == nil && skin == nil:
			item = named.Occurrence()
			body = l.appendCurrentWaterPlotNamedSkin(pass, named, scope.Camera, draw.RenderClass)
		default:
			return errors.New("Water Plot lost its exclusive captured family")
		}
		if hide == nil {
			body = l.window.isolateRefusedShape(item, body)
		}
		if body != nil || hide != nil {
			class, known := draw.SourceClass(i)
			return fmt.Errorf("Water %s Plot row %d: %w", scope.Role, i, waterPlotOccurrenceError(item, class, known, errors.Join(body, hide)))
		}
	}
	op := currentSourceNativeOperation{occurrence: uint64(len(packet.operations))}
	if err := l.window.appendCurrentSourceParts(&op, pass, first); err != nil {
		return err
	}
	packet.operations = append(packet.operations, op)
	return nil
}
