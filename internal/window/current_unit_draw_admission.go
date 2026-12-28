//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

var errCurrentUnitDrawAdmissionDeferred = errors.New("CURRENT draw admission belongs to its ordered receiver")

func currentUnitPublicationDrawAlive(publication *presentation.UnitFramePublication) (bool, error) {
	if publication == nil {
		return true, nil
	}
	for _, segment := range publication.Draws {
		var err error
		switch {
		case segment.Flag != nil:
			if packet := segment.Flag.Packet; packet != nil {
				if err = segment.Flag.ValidateProjection(); err == nil {
					err = currentWorldFlagPacketDrawBorrows(packet)
				}
				break
			}
			current := segment.Flag.State.Current
			if current == nil {
				return true, nil
			}
			err = currentUnitTreeDrawBorrows(current.Tree, current.Outer, -1, false)
		case segment.Effect != nil:
			if packet := segment.Effect.Packet; packet != nil {
				err = currentOrdinaryPacketDrawBorrows(packet, false)
			} else {
				view := segment.Effect.View
				if view.Cull.IsZero() {
					err = currentUnitTreeDrawBorrows(view.Tree, view.View.Root, -1, true)
				} else if err = segment.Effect.Validate(); err == nil {
					if segment.ViewIndex < 0 || segment.ViewIndex >= len(publication.Views) {
						err = errCurrentUnitDrawAdmissionDeferred
					} else if err = view.Cull.CheckCamera(nap.OrdinaryCurrentCullCamera(publication.Views[segment.ViewIndex].CurrentShaderDrawCamera())); err == nil {
						err = currentOrdinaryCullRows(view, func(item nap.CurrentDrawObject, _ nap.CurrentCullProjection) error {
							return currentOrdinaryDrawObjectBorrows(view.Tree, item)
						})
					}
				}
			}
		case segment.Parent != nil:
			draw := segment.Parent
			if err = draw.ValidateProjection(); err != nil {
				break
			}
			if packet := draw.Packet; packet != nil {
				err = currentUnitParentPacketDrawBorrows(packet)
				break
			}

			for _, object := range draw.Geometry {
				err = currentUnitGeometryDrawBorrows(draw.Tree, object, false)
				if err != nil {
					break
				}
			}
			for _, view := range draw.Views {
				if err != nil {
					break
				}
				err = visitCurrentParentOverlay(draw, view, func(item nap.CurrentDrawObject) error {
					return currentOrdinaryDrawObjectBorrows(draw.Tree, item)
				})
			}
		default:
			for _, view := range segment.Member.Views {
				if view.Packet != nil {
					if err = currentUnitPacketView(view); err == nil {
						err = currentOrdinaryPacketDrawBorrows(view.Packet, true)
					}
					if err != nil {
						break
					}
					continue
				}
				if view.Generated != nil {
					err = currentGeneratedTexturedDrawBorrow(view)
					if err != nil {
						break
					}
					continue
				}
				if view.Tree == nil || view.View.Space != -1 || view.View.Import < 0 {
					err = errCurrentUnitDrawAdmissionDeferred
					break
				}
				if !view.Cull.IsZero() {
					err = currentUnitCullDrawBorrows(view)
				} else {

					err = currentUnitTreeDrawBorrows(view.Tree, view.View.Root, view.View.Import, false)
				}
				if err != nil {
					break
				}
			}
		}
		if err != nil {
			if errors.Is(err, nap.ErrCurrentSkinDrawRetired) || errors.Is(err, nap.ErrCurrentParticleDrawRetired) || errors.Is(err, nap.ErrCurrentGeometryDrawRetired) || errors.Is(err, nap.ErrCurrentGeometryOccurrenceRetired) {
				return false, nil
			}

			return true, nil
		}
	}
	return true, nil
}

func currentUnitCullDrawBorrows(view presentation.UnitCurrentView) error {
	for index := 0; index < view.Cull.Len(); index++ {
		item, err := view.Cull.Row(index)
		if err != nil {
			return err
		}
		if item.View != view.View || item.Source != view.Source || item.LegacyParticle {
			return errCurrentUnitDrawAdmissionDeferred
		}
		if err := view.Tree.CheckCullDrawOccurrence(item); err != nil {
			return err
		}
		if item.Particle {
			if err := currentOrdinaryDrawObjectBorrows(view.Tree, item); err != nil {
				return err
			}
			continue
		}
		if err := currentUnitGeometryDrawBorrows(view.Tree, item.Object, true); err != nil {
			return err
		}
	}
	return nil
}

func currentUnitTreeDrawBorrows(tree *nap.CurrentTree, root, memberImport int, particles bool) error {
	if tree == nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	return tree.VisitCurrentDrawObjects(root, func(item nap.CurrentDrawObject) error {
		if memberImport >= 0 {
			if item.View.Import != memberImport || item.Particle {
				return nil
			}
		}
		if memberImport < 0 && particles {
			return currentOrdinaryDrawObjectBorrows(tree, item)
		}
		if item.Particle {

			return errCurrentUnitDrawAdmissionDeferred
		}
		return currentUnitGeometryDrawBorrows(tree, item.Object, memberImport >= 0)
	})
}

func currentOrdinaryDrawObjectBorrows(tree *nap.CurrentTree, item nap.CurrentDrawObject) error {
	if item.Particle {
		view, err := presentation.CurrentParticleDrawObject(tree, item.View, item.Object)
		if err != nil {
			return err
		}
		if view == nil || view.Current == nil {
			return errCurrentUnitDrawAdmissionDeferred
		}
		if view.Current.Active == 0 {
			return nil
		}
		_, err = view.Current.DrawBorrow().RendererData()
		return err
	}
	return currentOrdinaryGeometryDrawBorrows(tree, item.Object)
}

func currentUnitGeometryDrawBorrows(tree *nap.CurrentTree, object int, member bool) error {
	handle, err := tree.GeometrySkin(object)
	if err != nil || handle == nil {
		return err
	}
	if !member {

		return errCurrentUnitDrawAdmissionDeferred
	}

	shader, err := tree.GeometryShader(object)
	if err != nil {
		return err
	}
	skin, err := tree.SkinRendererBorrow(handle)
	if err != nil {
		return err
	}
	if err := skin.Admit(); err != nil {
		return err
	}
	if shader == nil {
		data, err := tree.GeometryData(object)
		if err != nil {
			return err
		}
		_, err = data.DrawBorrow()
		return err
	}
	partition, err := tree.SkinPartitionRendererBorrow(handle)
	if err != nil {
		return err
	}
	return partition.Admit()
}

func currentOrdinaryGeometryDrawBorrows(tree *nap.CurrentTree, object int) error {
	handle, err := tree.GeometrySkin(object)
	if err != nil || handle == nil {
		return err
	}
	shader, err := tree.GeometryShader(object)
	if err != nil {
		return err
	}
	if shader != nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	skin, err := tree.SkinRendererBorrow(handle)
	if err != nil {
		return err
	}
	if err = skin.Admit(); err != nil {
		return err
	}
	data, err := tree.GeometryData(object)
	if err != nil {
		return err
	}
	_, err = data.DrawBorrow()
	return err
}

func currentGeneratedTexturedDrawBorrow(view presentation.UnitCurrentView) error {
	if !view.Cull.IsZero() {
		item, err := view.Cull.Row(0)
		if err != nil {
			return err
		}
		if view.Tree == nil || view.Generated == nil || view.Generated.Packet != nil || view.Cull.Len() != 1 ||
			item.Object != view.Generated.Object || item.View.Root != view.Generated.Root {
			return errCurrentUnitDrawAdmissionDeferred
		}
		if err := view.Tree.CheckCullDrawOccurrence(item); err != nil {
			return err
		}
	}
	if view.Generated != nil && view.Generated.Packet != nil {
		if err := view.ValidateGeneratedProjection(); err != nil {
			return err
		}
		return currentUnitGeneratedPacketDrawBorrows(view.Generated.Packet)
	}
	if view.Tree == nil || view.Generated == nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	data, err := view.Tree.GeometryData(view.Generated.Object)
	if err != nil {
		return err
	}
	_, err = data.DrawBorrow()
	return err
}

type currentRenderPacketDrawRows interface {
	Len() int
	OrderedRow(int) (*nap.CurrentRigidDrawObservation, *nap.CurrentSkinCPUDrawObservation, *nap.CurrentNamedSkinDrawObservation)
	LegacyParticleRow(int) *nap.CurrentLegacyParticleDrawObservation
	ParticleRow(int) *nap.CurrentParticleDrawObservation
	NamedRigidRow(int) *nap.CurrentNamedRigidDrawObservation
	TailError() error
}

func currentOrdinaryPacketDrawBorrows(packet currentRenderPacketDrawRows, allowSkin bool) error {
	return currentRenderPacketDrawBorrows(packet, allowSkin, false)
}

func currentWorldFlagPacketDrawBorrows(packet currentRenderPacketDrawRows) error {
	return currentRenderPacketDrawBorrows(packet, false, true)
}

func currentNamedRigidDrawAdmission(geometry nap.CurrentGeometryDrawBorrow, unitPacket bool) error {
	if err := geometry.Admit(); err != nil {
		return err
	}

	if unitPacket {
		return nil
	}

	return errCurrentUnitDrawAdmissionDeferred
}

func currentRenderPacketDrawBorrows(packet currentRenderPacketDrawRows, allowSkin, flagNamed bool) error {
	for index := 0; index < packet.Len(); index++ {
		rigid, skin, named := packet.OrderedRow(index)
		legacy := packet.LegacyParticleRow(index)
		particle := packet.ParticleRow(index)
		namedRigid := packet.NamedRigidRow(index)
		switch {
		case namedRigid != nil && rigid == nil && skin == nil && named == nil && legacy == nil && particle == nil:
			if err := currentNamedRigidDrawAdmission(namedRigid.GeometryBorrow(), allowSkin && !flagNamed); err != nil {
				return err
			}
		case rigid != nil && skin == nil && named == nil && legacy == nil && namedRigid == nil && particle == nil:
			if err := rigid.GeometryBorrow().Admit(); err != nil {
				return err
			}
			borrow, err := rigid.DataBorrow()
			if err != nil {
				return err
			}
			if err := borrow.Admit(); err != nil {
				return err
			}
		case skin != nil && rigid == nil && named == nil && legacy == nil && namedRigid == nil && particle == nil:
			if !allowSkin && !flagNamed {

				return errCurrentUnitDrawAdmissionDeferred
			}
			if err := currentSkinCPUPacketDrawBorrows(skin); err != nil {
				return err
			}
		case named != nil && rigid == nil && skin == nil && legacy == nil && namedRigid == nil && particle == nil:
			if flagNamed {
				if err := named.GeometryBorrow().Admit(); err != nil {
					return err
				}

				return errCurrentUnitDrawAdmissionDeferred
			}
			if !allowSkin || named.SkinInstance() == nil {
				return errCurrentUnitDrawAdmissionDeferred
			}
			shader, err := named.GeometryShader()
			if err != nil {
				return err
			}
			if shader == nil {
				return errCurrentUnitDrawAdmissionDeferred
			}
			if err := currentNamedSkinPacketDrawBorrows(named); err != nil {
				return err
			}
		case legacy != nil && rigid == nil && skin == nil && named == nil && namedRigid == nil && particle == nil:
			if flagNamed {
				return errCurrentUnitDrawAdmissionDeferred
			}
			if allowSkin {
				unit, ok := packet.(*presentation.OrdinaryRenderPacket)
				if !ok || unit.CheckUnitLegacyParticle(index, legacy) != nil {
					return errCurrentUnitDrawAdmissionDeferred
				}
			}
			if err := legacy.GeometryBorrow().Admit(); err != nil {
				return err
			}
			borrow, err := legacy.DataBorrow()
			if err != nil {
				return err
			}
			if err := borrow.Admit(); err != nil {
				return err
			}
		case particle != nil && rigid == nil && skin == nil && named == nil && legacy == nil && namedRigid == nil:
			if flagNamed {
				return errCurrentUnitDrawAdmissionDeferred
			}
			if allowSkin {
				unit, ok := packet.(*presentation.OrdinaryRenderPacket)
				if !ok || unit.CheckUnitParticle(index, particle) != nil {
					return errCurrentUnitDrawAdmissionDeferred
				}
			}
			if err := particle.GeometryBorrow().Admit(); err != nil {
				return err
			}
			streams, err := particle.Streams()
			if err != nil {
				return err
			}
			if streams.Active == 0 {
				continue
			}
			borrow, err := particle.DataBorrow()
			if err != nil {
				return err
			}
			if _, err := borrow.RendererData(); err != nil {
				return err
			}
			if allowSkin {

				continue
			}

			return errCurrentUnitDrawAdmissionDeferred
		default:
			return errCurrentUnitDrawAdmissionDeferred
		}
	}
	if packet.TailError() != nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	return nil
}

func currentSkinCPUPacketDrawBorrows(row *nap.CurrentSkinCPUDrawObservation) error {
	shape := row.Shape()
	if row.SkinInstance() == nil || shape.Bones == 0 || shape.SkinIssue != "" || shape.Shader != "" {
		return errCurrentUnitDrawAdmissionDeferred
	}
	shader, err := row.GeometryShader()
	if err != nil {
		return err
	}
	if shader != nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	skin, err := row.SkinRendererBorrow()
	if err != nil {
		return err
	}
	if err := skin.Admit(); err != nil {
		return err
	}
	data, err := row.DataBorrow()
	if err != nil {
		return err
	}
	if err := data.Admit(); err != nil {
		return err
	}

	return row.GeometryBorrow().Admit()
}

func currentNamedSkinPacketDrawBorrows(row *nap.CurrentNamedSkinDrawObservation) error {
	if row.SkinInstance() == nil {
		return row.GeometryBorrow().Admit()
	}
	skin, err := row.SkinRendererBorrow()
	if err != nil {
		return err
	}
	if err := skin.Admit(); err != nil {
		return err
	}
	partition, err := row.SkinPartitionRendererBorrow()
	if err != nil {
		return err
	}
	if err := partition.Admit(); err != nil {
		return err
	}

	return row.GeometryBorrow().Admit()
}

func currentUnitParentProjectionAdmission(publication *presentation.UnitFramePublication) error {
	if publication == nil {
		return nil
	}
	for _, segment := range publication.Draws {
		draw := segment.Parent
		if draw == nil || draw.Packet == nil {
			continue
		}
		if segment.Flag != nil || segment.Effect != nil {
			return errors.New("Parent packet mixed physical draw identities")
		}
		if err := draw.ValidateProjection(); err != nil {
			return err
		}
		camera, err := currentUnitDrawCamera(publication, segment.ViewIndex)
		if err != nil {
			return err
		}
		if draw.Packet.Camera() != camera {
			return errors.New("Parent packet lost its exact immutable retained camera")
		}
	}
	return nil
}

func currentUnitParentPacketDrawBorrows(packet *presentation.UnitParentRenderPacket) error {
	if packet == nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	observation := packet.Observation()
	if observation == nil {
		return nil
	}
	if _, err := observation.Draw(); err != nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	return currentUnitParentObservationDrawBorrows(observation)
}

func currentUnitParentObservationDrawBorrows(observation *nap.CurrentGeneratedColorDrawObservation) error {
	if err := observation.GeometryBorrow().Admit(); err != nil {
		return err
	}
	data, err := observation.DataBorrow()
	if err != nil {
		return err
	}
	return data.Admit()
}

func currentUnitGeneratedProjectionAdmission(publication *presentation.UnitFramePublication) error {
	if publication == nil {
		return nil
	}
	for _, segment := range publication.Draws {
		for _, view := range segment.Member.Views {
			if view.Generated == nil || view.Generated.Packet == nil {
				continue
			}
			if segment.Parent != nil || segment.Flag != nil || segment.Effect != nil {
				return errors.New("generated packet mixed physical draw identities")
			}
			if err := view.ValidateGeneratedProjection(); err != nil {
				return err
			}
			camera, err := currentUnitDrawCamera(publication, segment.ViewIndex)
			if err != nil {
				return err
			}
			if view.Generated.Packet.Camera() != camera {
				return errors.New("generated packet lost its exact immutable retained camera")
			}
		}
	}
	return nil
}

func currentUnitGeneratedPacketDrawBorrows(packet *presentation.UnitGeneratedTexturedRenderPacket) error {
	if packet == nil || packet.Observation() == nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	observation := packet.Observation()
	if _, err := observation.Draw(); err != nil {
		return errCurrentUnitDrawAdmissionDeferred
	}
	if err := observation.GeometryBorrow().Admit(); err != nil {
		return err
	}
	data, err := observation.DataBorrow()
	if err != nil {
		return err
	}
	if err = data.Admit(); err != nil {
		return err
	}
	return errCurrentUnitDrawAdmissionDeferred
}
