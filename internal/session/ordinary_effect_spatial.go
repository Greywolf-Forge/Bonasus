// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"errors"
)

func (m *ordinaryEffectModel) SpatialVisible() (bool, error) {
	if m == nil || m.retired || m.retiring {
		return false, errors.New("ordinary spatial effect reached a retired physical model")
	}
	if m.visible == nil {
		return false, &nap.UnsupportedCurrent{Operation: "effect: active render mask is missing"}
	}
	return m.visible()
}
func (m *ordinaryEffectModel) SpatialFlags() uint32     { return m.fields.Flags }
func (m *ordinaryEffectModel) SpatialRootPresent() bool { return m.tree != nil && m.root >= 0 }
func (m *ordinaryEffectModel) SpatialReady() (bool, error) {
	return unitSpatialReady(&m.fields, m.readVisibilityDD)
}
func (m *ordinaryEffectModel) SpatialRenderClass() int32 { return m.renderClass }

func (m *ordinaryEffectModel) spatialRadius() (float32, error) {
	if m.defaultSize > 0 {
		return m.defaultSize, nil
	}
	if m.root < 0 {
		return 0, nil
	}
	bound, err := m.tree.Bound(m.root)
	return bound.Radius, err
}
func (m *ordinaryEffectModel) spatialCenter() ([3]float32, error) {
	if m.root < 0 {
		return [3]float32{}, nil
	}
	bound, err := m.tree.Bound(m.root)
	return bound.Center, err
}
func (m *ordinaryEffectModel) initializeSpatial(defaultSize func() (float32, error)) error {
	var err error
	m.spatial, err = newEntitySpatialDescriptor(m, &m.fields)
	if err != nil {
		return err
	}
	return initializeEntitySpatialDescriptorWith(m.tree, m.root, nil, &m.fields, defaultSize, m.spatialRadius, m.spatialCenter)
}

func (m *ordinaryEffectModel) setPosition(point [3]float32, relocate func([3]float32) error, afterPosition func() error) error {
	if m.root < 0 {
		return nil
	}
	local, err := m.tree.Local(m.root)
	if err != nil {
		return err
	}
	if local.Translation == point {
		return nil
	}
	local.Translation = point
	if err := m.tree.SetLocal(m.root, local); err != nil {
		return err
	}
	m.fields.Flags |= 2
	if m.fields.Descriptor != nil {
		center := [3]float32{point[0], point[1], float32(pc24.Add(float64(point[2]), float64(m.fields.HeightOffset)))}
		if relocate == nil {
			return &nap.UnsupportedCurrent{Operation: "effect: spatial relocation handler is missing"}
		}
		if err := relocate(center); err != nil {
			return err
		}
	}
	if afterPosition == nil {
		return &nap.UnsupportedCurrent{Operation: "effect: position metadata update is unavailable"}
	}
	return afterPosition()
}

func (m *ordinaryEffectModel) pose(animationDisabled func() (bool, error), terrain nap.CurrentTerrainSample, position func([3]float32) error) error {
	if m.retiring || m.retired {
		return errors.New("ordinary effect POSE reached retired model")
	}
	if ref := m.attachment.Borrow(); !ref.IsNull() {
		tree, object, err := ref.Resolve()
		if err != nil {
			return err
		}
		world, err := tree.World(object)
		if err != nil {
			return err
		}
		if position == nil {
			return &nap.UnsupportedCurrent{Operation: "effect: model position handler is missing"}
		}
		if err := position(world.Translation); err != nil {
			return err
		}
	}

	if animation := m.animation; animation != nil {
		if wrapper := animation.wrapper; wrapper != nil {
			flags := m.fields.Flags
			if flags&0x2000 == 0 {
				if animationDisabled == nil {
					return &nap.UnsupportedCurrent{Operation: "ordinary Actor POSE lacks actual Host+110"}
				}
				disabled, err := animationDisabled()
				if err != nil {
					return err
				}
				if !disabled && flags&4 != 0 {
					if err := animation.advance(wrapper, m.fields.PoseTime); err != nil {
						return err
					}
					m.fields.Flags |= 2
				}
			}
		}
	}
	if m.root >= 0 {
		if err := m.applyScale(1); err != nil {
			return err
		}
		if m.fields.Flags&6 != 0 {
			if err := m.tree.Update(m.root, nap.CurrentUpdate{Time: m.fields.PoseTime, VisitHidden: true, Controllers: true}); err != nil {
				return err
			}
		}
	}
	if m.metadata.HasNodes() {
		if animationDisabled == nil {
			return &nap.UnsupportedCurrent{Operation: "effect: frame update service is missing"}
		}
		disabled, err := animationDisabled()
		if err != nil {
			return err
		}
		if !disabled {
			if err := m.advanceModelMetadata(m.tree, func() int { return m.root }, terrain); err != nil {
				return err
			}
		}
	}
	return nil
}
func (m *ordinaryEffectModel) rootWorld() ([3]float32, error) {
	if m.tree == nil || m.root < 0 {
		return [3]float32{}, errors.New("ordinary spatial key suffix lost actual model+C")
	}
	world, err := m.tree.World(m.root)
	return world.Translation, err
}

var _ presentation.EntitySpatialModel = (*ordinaryEffectModel)(nil)

func (m *ordinaryEffectModel) positionMetadataSuffix() error {
	if m.entityModelCutRecords() != nil && m.root >= 0 {
		if err := m.tree.Update(m.root, nap.CurrentUpdate{VisitHidden: true, Controllers: true}); err != nil {
			return err
		}
		m.fields.FinishUpdate()
		return &nap.UnsupportedCurrent{Operation: "effect: cut geometry reload is missing after relocation"}
	}
	if m.metadata.HasContourGeometry() {
		if m.root >= 0 {
			if err := m.tree.Update(m.root, nap.CurrentUpdate{Controllers: false, VisitHidden: true}); err != nil {
				return err
			}
		}
		return &nap.UnsupportedCurrent{Operation: "effect: retained contour projection is unavailable"}
	}
	return nil
}
