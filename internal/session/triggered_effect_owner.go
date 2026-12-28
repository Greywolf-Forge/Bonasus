// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"slices"
)

type triggeredEffectObject interface {
	update(float32) error
	expired() (bool, error)
	destroy() error
}
type triggeredEffectEntry struct {
	value                         triggeredEffectObject
	updateFailure, destroyFailure error
	destroyed                     bool
}
type triggeredEffectOwner struct {
	entries  []*triggeredEffectEntry
	walking  bool
	retiring *triggeredEffectEntry
}

func (o *triggeredEffectOwner) append(value triggeredEffectObject) error {
	if value == nil {
		return errors.New("effect factory returned no physical object")
	}
	if o.walking || o.retiring != nil {
		return errors.New("effect insertion reached an active or failed source traversal")
	}
	o.entries = append(o.entries, &triggeredEffectEntry{value: value})
	return nil
}
func (o *triggeredEffectOwner) update(delta float32) error {
	if o.walking || o.retiring != nil {
		return errors.New("effect update reached an active traversal or incomplete destructor")
	}
	o.walking = true
	defer func() { o.walking = false }()
	for index := 0; index < len(o.entries); {
		entry := o.entries[index]
		if entry.destroyed {
			return errors.New("effect update reached a destroyed Clear prefix")
		}
		if entry.updateFailure != nil {
			return entry.updateFailure
		}
		entry.updateFailure = entry.value.update(delta)
		if entry.updateFailure != nil {
			return entry.updateFailure
		}
		expired, err := entry.value.expired()
		if err != nil {
			entry.updateFailure = err
			return err
		}
		if !expired {
			index++
			continue
		}
		if err := o.retireAt(index, "expiry"); err != nil {
			return err
		}

	}
	return nil
}
func (o *triggeredEffectOwner) clear() error {
	if o.walking {
		return errors.New("effect Clear reached an active source traversal")
	}
	if o.retiring != nil {
		if o.retiring.destroyFailure != nil {
			return o.retiring.destroyFailure
		}
		return errors.New("effect Clear reached an incomplete destructor")
	}
	o.walking = true
	defer func() { o.walking = false }()
	for _, entry := range o.entries {
		if entry.destroyed {
			return errors.New("effect Clear reached its destroyed prefix")
		}
		if entry.destroyFailure != nil {
			return entry.destroyFailure
		}
		observed := beginMissionEffectRetirement("clear", o, entry.value)
		entry.destroyFailure = entry.value.destroy()
		if entry.destroyFailure != nil {
			if observed != nil {
				observed(entry.destroyFailure)
			}
			return entry.destroyFailure
		}
		entry.destroyed = true
		if observed != nil {
			observed(nil)
		}
	}

	o.entries = nil
	return nil
}

func (o *triggeredEffectOwner) retireAt(index int, reason string) error {
	entry := o.entries[index]
	o.entries = slices.Delete(o.entries, index, index+1)
	o.retiring = entry
	observed := beginMissionEffectRetirement(reason, o, entry.value)
	entry.destroyFailure = entry.value.destroy()
	if entry.destroyFailure != nil {
		if observed != nil {
			observed(entry.destroyFailure)
		}
		return entry.destroyFailure
	}
	entry.destroyed = true
	o.retiring = nil
	if observed != nil {
		observed(nil)
	}
	return nil
}

func (o *triggeredEffectOwner) retireMissionEffect(candidate *ordinaryEffectInstance) error {
	if o.retiring != nil {
		if o.retiring.destroyFailure != nil {
			return o.retiring.destroyFailure
		}
		return errors.New("mission effect removal reached an incomplete destructor")
	}
	if o.walking {
		return errors.New("mission effect removal reached an active source traversal")
	}
	o.walking = true
	defer func() { o.walking = false }()
	for index, entry := range o.entries {
		if entry.destroyed {
			return errors.New("mission effect lookup reached a destroyed Clear prefix")
		}
		if entry.destroyFailure != nil {
			return entry.destroyFailure
		}
		if entry.value == candidate {
			return o.retireAt(index, "mission")
		}
	}
	return nil
}
