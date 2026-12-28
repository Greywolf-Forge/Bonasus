// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
)

type particleCollider interface {
	updateColliderWorld() error
	queryCollider(previous float32, candidate *float32, data *ParticleData, index uint16) (particleCollider, error)
	applyCollider(now float32, data *ParticleData, index uint16) error
}

type particleColliderManager struct{ first particleCollider }

func (m *particleColliderManager) update(data *ParticleData, now float32, previous func() (float32, error)) error {
	if m == nil || data == nil {
		return errors.New("particle collider manager has no physical owner or Data")
	}
	if m.first != nil && data.Active > 0 {
		if err := m.first.updateColliderWorld(); err != nil {
			return err
		}
	}
	for index := uint16(0); index < data.Active; index++ {
		if previous == nil {
			return errors.New("particle collider manager has no reached target clock")
		}
		old, err := previous()
		if err != nil {
			return err
		}
		candidate := now
		var result particleCollider
		if m.first != nil {
			if result, err = m.first.queryCollider(old, &candidate, data, index); err != nil {
				return err
			}
		}
		if result != nil {
			if err = result.applyCollider(now, data, index); err != nil {
				return err
			}
		} else {
			candidate = old
		}
		if int(index) >= len(data.Descriptions) {
			return fmt.Errorf("particle collider LastUpdate store %d exceeds reached description storage %d", index, len(data.Descriptions))
		}
		data.Descriptions[index].LastUpdate = candidate
	}
	return nil
}
