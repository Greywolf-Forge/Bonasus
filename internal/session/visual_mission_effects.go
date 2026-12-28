// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"slices"
)

type visualMissionEffects struct {
	slot       *ordinaryEffectSlot
	values     []*ordinaryEffectInstance
	destroying bool
	destroyed  bool
	failure    error
}

func (m *visualMissionEffects) appendEffect(effect *ordinaryEffectInstance) error {
	if m.failure != nil {
		return m.failure
	}
	if m.destroying || m.destroyed {
		err := errors.New("mission effect append reached an active or completed destructor")
		if m.destroying {
			m.failure = err
		}
		return err
	}
	if effect == nil {
		return errors.New("mission effect append lacks its actual wrapper")
	}
	m.values = append(m.values, effect)
	traceMissionBase(m, "append", effect, nil)
	return nil
}

func (m *visualMissionEffects) destroyEffects(derived func()) (err error) {
	if m.failure != nil {
		return m.failure
	}
	if m.destroying {
		m.failure = errors.New("mission effect destruction reentered its active continuation")
		return m.failure
	}
	if m.destroyed {
		return nil
	}
	m.destroying = true
	defer func() {
		m.destroying = false
		if m.failure != nil {
			err = m.failure
		} else if err != nil {
			m.failure = err
		}
		traceMissionBase(m, "base_end", nil, err)
	}()
	if derived != nil {
		derived()
		if m.failure != nil {
			return m.failure
		}
	}

	candidates := slices.Clone(m.values)
	for _, candidate := range candidates {
		if m.slot == nil {
			return errors.New("mission effect destructor lacks its actual global slot")
		}
		owner := m.slot.owner
		if owner == nil {
			continue
		}
		actual := owner.retireMissionEffect(candidate)
		if m.failure != nil {
			return m.failure
		}
		if actual != nil {
			return actual
		}
	}
	m.values = nil
	m.destroyed = true
	return nil
}
