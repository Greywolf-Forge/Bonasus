// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

type UnitShaderRoleProjection func(
	resume func() (*OrdinaryRenderPacket, []*nap.CurrentNamedSkinDrawObservation, nap.CurrentRigidDrawClass, error),
) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error)

type unitPacketMode uint8

const (
	unitStandard unitPacketMode = iota
	unitMixed
	unitShaderSpan
)

func CapturePreparedUnitRenderPacket(origin *nap.CurrentImport, root int, source string, camera WorldFrame, project ...UnitShaderRoleProjection) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
	return capturePreparedUnitRenderPacket(origin, root, source, camera, nap.CurrentCullProjection{}, unitStandard, project...)
}

func CaptureCulledUnitRenderPacket(origin *nap.CurrentImport, root int, source string, camera WorldFrame, projection nap.CurrentCullProjection, project ...UnitShaderRoleProjection) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
	if projection.IsZero() {
		return nil, 0, errors.New("Unit cull packet requires its completed output")
	}
	return capturePreparedUnitRenderPacket(origin, root, source, camera, projection, unitStandard, project...)
}

func CaptureMixedUnitRenderPacket(origin *nap.CurrentImport, root int, source string, camera WorldFrame, projection nap.CurrentCullProjection, project ...UnitShaderRoleProjection) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
	if projection.IsZero() {
		return nil, 0, errors.New("Unit cull packet requires its completed output")
	}
	return capturePreparedUnitRenderPacket(origin, root, source, camera, projection, unitMixed, project...)
}

func CaptureUnitShaderSpan(origin *nap.CurrentImport, root int, source string, camera WorldFrame, span nap.CurrentCullProjection) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
	return capturePreparedUnitRenderPacket(origin, root, source, camera, span, unitShaderSpan)
}

func (p *OrdinaryRenderPacket) CheckUnitParticle(index int, particle *nap.CurrentParticleDrawObservation) error {
	if p == nil || index < 0 || index >= p.Len() || particle == nil || p.ParticleRow(index) != particle {
		return errors.New("Unit particle requires its culled import packet")
	}
	item := particle.Occurrence()
	if !item.Particle || item.LegacyParticle {
		return errors.New("Unit particle lost its reached import")
	}
	return p.checkUnitParticleItem(index, item, particle.ImportIdentity())
}

func (p *OrdinaryRenderPacket) CheckUnitLegacyParticle(index int, particle *nap.CurrentLegacyParticleDrawObservation) error {
	if p == nil || index < 0 || index >= p.Len() || particle == nil || p.LegacyParticleRow(index) != particle {
		return errors.New("Unit particle requires its culled import packet")
	}
	item := particle.Occurrence()
	if item.Particle || !item.LegacyParticle {
		return errors.New("Unit particle lost its reached import")
	}
	return p.checkUnitParticleItem(index, item, particle.ImportIdentity())
}

func (p *OrdinaryRenderPacket) checkUnitParticleItem(index int, item nap.CurrentDrawObject, identity nap.CurrentImportIdentity) error {
	if p.cull.IsZero() || p.GeneratedGeometryRow(index) != nil {
		return errors.New("Unit particle requires its culled import packet")
	}
	if err := p.cull.CheckRow(index, item); err != nil {
		return err
	}
	if p.identity.IsNull() || identity != p.identity || item.View != p.rootView || item.Source != p.source {
		return errors.New("Unit particle lost its reached import")
	}
	return nil
}

func capturePreparedUnitRenderPacket(origin *nap.CurrentImport, root int, source string, camera WorldFrame, projection nap.CurrentCullProjection, mode unitPacketMode, project ...UnitShaderRoleProjection) (result *OrdinaryRenderPacket, legacy nap.CurrentRigidDrawClass, err error) {
	if origin == nil || origin.Tree() == nil || origin.Identity().IsNull() || root < 0 {
		return nil, 0, errors.New("Unit packet DRAW lacks its physical CURRENT import/root")
	}
	if len(project) > 1 || (len(project) == 1 && project[0] == nil) {
		return nil, 0, errors.New("Unit packet requires at most one shader role projection")
	}
	tree := origin.Tree()
	if mode == unitShaderSpan {
		if err := projection.CheckUnitShaderSpan(tree, root); err != nil {
			return nil, 0, err
		}
	}
	defer func() {
		if mode != unitShaderSpan && !projection.IsZero() && result != nil && err == nil {
			if finishErr := tree.CompleteCullPacket(projection); finishErr != nil {
				result, legacy, err = nil, 0, finishErr
			}
		}
	}()
	var view nap.CurrentView
	if projection.IsZero() {
		view, err = origin.View(root, -1)
	} else {
		if err = projection.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
			return nil, 0, err
		}
		identity, identityErr := projection.ImportIdentity()
		first, rowErr := projection.Row(0)
		if identityErr != nil || rowErr != nil || identity != origin.Identity() || first.View.Root != root || first.Source != source {
			return nil, 0, errors.New("Unit cull packet lost its one actual import/source")
		}
		view = first.View
	}
	if err != nil {
		return nil, 0, err
	}
	packet := &OrdinaryRenderPacket{identity: origin.Identity(), rootView: view, source: source, camera: camera, cull: projection}
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	var pose *nap.Pose
	count := projection.Len()
	if projection.IsZero() {
		pose, err = tree.InstanceForShaderDraw(view)
		if err != nil {
			packet.tail = fmt.Errorf("Unit packet view construction: %w", err)
			return packet, 0, nil
		}
		pose.Viewpoint, pose.CameraBasis = &eye, &basis
		if err := pose.ObserveShaderDraw(); err != nil {
			packet.tail = fmt.Errorf("Unit packet view observation: %w", err)
			return packet, 0, nil
		}
		count = len(pose.Shapes)
	}

	shapeAt := func(index int, item nap.CurrentDrawObject) (nap.RestShape, error) {
		if projection.IsZero() {
			return pose.Shapes[index], nil
		}
		span, err := projection.Slice(index, index+1)
		if err != nil {
			return nap.RestShape{}, err
		}
		shape, err := tree.CullShapeMetadata(item.View, span, eye, basis)
		if err != nil {
			return nap.RestShape{}, err
		}
		if int(shape.Object) != item.Object {
			return nap.RestShape{}, errors.New("Unit cull structural read lost its reached Geometry")
		}
		return shape, nil
	}
	var capture func(int, nap.CurrentRigidDrawClass) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error)
	capture = func(start int, resumeFamily nap.CurrentRigidDrawClass) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
		resumed := resumeFamily != 0
		for index := start; index < count; index++ {
			var item nap.CurrentDrawObject
			if projection.IsZero() {
				item = nap.CurrentDrawObject{View: view, Object: int(pose.Shapes[index].Object), Source: source}
			} else {
				var err error
				item, err = projection.Row(index)
				if err != nil {
					return nil, 0, errors.New("Unit cull packet changed its exact output order")
				}
			}

			family := resumeFamily
			if !resumed || index != start {
				if projection.IsZero() && !tree.VisibleFrom(view.Root, item.Object) {
					continue
				}
				var err error
				family, err = tree.ClassifyCurrentRigidDraw(item)
				if err != nil {
					packet.failedItem, packet.hasFailedItem = item, true
					packet.tail = fmt.Errorf("Unit packet physical family: %w", err)
					break
				}
			}
			switch family {
			case nap.CurrentRigidDrawSource:
				tree.PrepareCurrentUnitTexturePublication(item.Object)
				row, err := tree.CaptureCurrentRigidDraw(item, eye, basis)
				if err != nil {
					packet.failedItem, packet.hasFailedItem = item, true
					packet.tail = err
					return packet, 0, nil
				}
				packet.rows = append(packet.rows, ordinaryRenderRow{rigid: row})
			case nap.CurrentRigidDrawDefaultSkin:

				tree.PrepareCurrentUnitTexturePublication(item.Object)
				row, err := tree.CaptureCurrentSkinCPUDraw(item, eye, basis)
				if err != nil {
					packet.failedItem, packet.hasFailedItem = item, true
					packet.tail = err
					return packet, 0, nil
				}
				if silvestris.X2() {
					row.ProjectSkinCPUStreams()
				}
				packet.rows = append(packet.rows, ordinaryRenderRow{skinCPU: row})
			case nap.CurrentRigidDrawSkin:

				if !resumed && mode != unitShaderSpan {
					shape, err := shapeAt(index, item)
					if err != nil {
						packet.failedItem, packet.hasFailedItem = item, true
						packet.tail = fmt.Errorf("Unit packet reached named Skin view: %w", err)
						return packet, 0, nil
					}
					if selection, selected := shape.CurrentShaderSelection(); selected &&
						selection.Initialized && selection.Technique != nil {

						src := selection.Technique.Source()
						mech := src.EffectSHA256 == "987d2a657d5cd2fd3ce5c05b7e282ea296fd3d071e977bae6ace575e1983057c" && src.Ordinal == 2
						if selection.Declaration != nil {
							stageFamily, _, _, err := nap.RecognizeCurrentSkinStages(selection.Technique)
							mech = err == nil && stageFamily == nap.CurrentSkinStageMech
						}
						if mech {
							if len(project) == 0 {
								return nil, family, nil
							}

							return projectUnitShaderRole(project[0], len(packet.rows), func() (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
								return capture(index, family)
							})
						}
					}
				}

				tree.PrepareCurrentUnitTexturePublication(item.Object)
				row, err := tree.CaptureCurrentNamedSkinDraw(item, eye, basis)
				if err != nil {
					packet.failedItem, packet.hasFailedItem = item, true

					packet.tail = fmt.Errorf("Unit packet named Skin capture: %w", err)
					return packet, 0, nil
				}
				shape := row.Shape()
				selection, selected := shape.CurrentShaderSelection()
				if selected && selection.Initialized && selection.Technique != nil && selection.Declaration != nil {
					stageFamily, _, _, err := nap.RecognizeCurrentSkinStages(selection.Technique)
					if err == nil && stageFamily == nap.CurrentSkinStageFOW {

						return nil, family, nil
					}
				}

				packet.rows = append(packet.rows, ordinaryRenderRow{namedSkin: row})
			case nap.CurrentRigidDrawCommonContour:

				return nil, nap.CurrentRigidDrawGenerated, nil
			case nap.CurrentRigidDrawNamed:
				if mode == unitStandard || mode == unitMixed && len(project) == 0 {
					return nil, family, nil
				}
				shape, err := shapeAt(index, item)
				if err != nil {
					packet.failedItem, packet.hasFailedItem, packet.tail = item, true, err
					return packet, 0, nil
				}
				sel, ok := shape.CurrentShaderSelection()
				if !ok || !sel.Initialized || sel.Technique == nil || sel.Technique.Source().EffectSHA256 != nap.CurrentFlagEffectSHA {
					return nil, family, nil
				}
				if !resumed && mode != unitShaderSpan {
					return projectUnitShaderRole(project[0], len(packet.rows), func() (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) { return capture(index, family) })
				}
				tree.PrepareCurrentUnitTexturePublication(item.Object)
				row, err := tree.CaptureCurrentNamedRigidDraw(item, eye, basis)
				if err != nil {
					packet.failedItem, packet.hasFailedItem, packet.tail = item, true, err
					return packet, 0, nil
				}
				packet.rows = append(packet.rows, ordinaryRenderRow{namedRigid: row})
			case nap.CurrentRigidDrawParticles:
				if mode != unitShaderSpan {
					return nil, family, nil
				}
				tree.PrepareCurrentBaseTexturePublication(item.Object)
				if err := PrepareUnitParticleTexture(tree, item); err != nil {
					return nil, 0, err
				}
				row, err := tree.CaptureCurrentParticleDraw(item)
				if err != nil {
					return nil, 0, err
				}
				packet.rows = append(packet.rows, ordinaryRenderRow{particle: row})
			case nap.CurrentRigidDrawLegacyParticles:
				if mode != unitShaderSpan {
					return nil, family, nil
				}
				tree.PrepareCurrentBaseTexturePublication(item.Object)
				if err := PrepareUnitParticleTexture(tree, item); err != nil {
					return nil, 0, err
				}
				row, err := tree.CaptureCurrentLegacyParticleDraw(item)
				if err != nil {
					return nil, 0, err
				}
				packet.rows = append(packet.rows, ordinaryRenderRow{legacyParticle: row})
			case nap.CurrentRigidDrawGenerated:

				return nil, family, nil
			default:
				packet.failedItem, packet.hasFailedItem = item, true
				packet.tail = errors.New("Unit packet DRAW has no classified physical projection family")
				return packet, 0, nil
			}
		}
		return packet, 0, nil
	}
	return capture(0, 0)
}

func projectUnitShaderRole(project UnitShaderRoleProjection, prefix int, capture func() (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error)) (*OrdinaryRenderPacket, nap.CurrentRigidDrawClass, error) {
	active, called, repeated := true, false, false
	defer func() {
		active = false
		capture = nil
	}()
	var captured *OrdinaryRenderPacket
	var capturedFamily nap.CurrentRigidDrawClass
	var captureErr error
	projected, family, err := project(func() (*OrdinaryRenderPacket, []*nap.CurrentNamedSkinDrawObservation, nap.CurrentRigidDrawClass, error) {
		if !active || called {
			repeated = true
			return nil, nil, 0, errors.New("Unit shader role continuation is closed or already consumed")
		}
		called = true
		captured, capturedFamily, captureErr = capture()
		if captured == nil || captureErr != nil {
			return captured, nil, capturedFamily, captureErr
		}
		var rows []*nap.CurrentNamedSkinDrawObservation
		for _, row := range captured.rows[prefix:] {
			if row.namedSkin != nil {
				rows = append(rows, row.namedSkin)
			}
		}
		return captured, rows, capturedFamily, nil
	})
	if err != nil {
		return nil, 0, err
	}
	if !called || repeated || captureErr != nil || projected != captured || family != capturedFamily {
		return nil, 0, errors.New("Unit shader role projection did not return its actual single continuation result")
	}
	return projected, family, nil
}

func PrepareUnitParticleTexture(tree *nap.CurrentTree, item nap.CurrentDrawObject) error {
	if item.LegacyParticle {
		active, err := tree.LegacyParticleActive(item)
		if err != nil || active == 0 {
			return err
		}
	} else {
		particle, err := CurrentParticleDrawObject(tree, item.View, item.Object)
		if err != nil {
			return err
		}
		if particle.Current == nil || particle.Current.Active == 0 {
			return nil
		}
	}
	surface, err := tree.SurfaceForParticleDrawObject(item.View, item.Object)
	if err != nil {
		return err
	}
	if surface.Texturing == nil || surface.Shader != "" {
		return nil
	}
	maps := surface.Texturing.Textures
	for _, slot := range [...]int{0, 4} {
		if slot < len(maps) && maps[slot].Enabled && maps[slot].HasTransform {
			if err := tree.PrepareParticleDrawTexture(item.View, item.Object, slot); err != nil {
				return err
			}
		}
	}
	return nil
}
