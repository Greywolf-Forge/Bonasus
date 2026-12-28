// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"slices"

	"bonasusx5/internal/nap"
)

type missionUnit struct {
	sdk    uintptr
	serial uint64
}

type visualMission interface {
	initialize() error
	update(float32) error
	contains(missionUnit) bool
	expired() bool
	cleanup() error
	appendEffect(*ordinaryEffectInstance) error
	destroy() error
}

type visualMissionEntry struct {
	value                                                      visualMission
	initFailure, updateFailure, cleanupFailure, destroyFailure error
	destroyed                                                  bool
}

type visualMissionOwner struct {
	entries      []*visualMissionEntry
	walking      bool
	initializing int
}

func (o *visualMissionOwner) append(value visualMission) error {
	if value == nil {
		return errors.New("visual mission factory returned no object")
	}
	if err := o.destructionFailure(); err != nil {
		return err
	}
	if o.walking {
		return &nap.UnsupportedCurrent{Operation: "visual mission append during an active source vector traversal"}
	}
	entry := &visualMissionEntry{value: value}
	o.entries = append(o.entries, entry)
	o.initializing++
	defer func() { o.initializing-- }()
	entry.initFailure = value.initialize()
	return entry.initFailure
}

func (o *visualMissionOwner) first(unit missionUnit) (visualMission, error) {
	if err := o.destructionFailure(); err != nil {
		return nil, err
	}
	for _, entry := range o.entries {
		if entry.destroyed {
			return nil, &nap.UnsupportedCurrent{Operation: "visual mission lookup reached a destroyed slot after partial Clear"}
		}
		if entry.value.contains(unit) {
			return entry.value, nil
		}
	}
	return nil, nil
}
func (o *visualMissionOwner) contains(unit missionUnit) (bool, error) {
	value, err := o.first(unit)
	return value != nil, err
}

func (o *visualMissionOwner) destructionFailure() error {
	for _, entry := range o.entries {
		if entry.destroyFailure != nil {
			return entry.destroyFailure
		}
	}
	return nil
}

func (o *visualMissionOwner) beginWalk() error {
	if err := o.destructionFailure(); err != nil {
		return err
	}
	if o.walking || o.initializing != 0 {
		return &nap.UnsupportedCurrent{Operation: "reentrant visual mission vector mutation lacks a source traversal contract"}
	}
	o.walking = true
	return nil
}
func (o *visualMissionOwner) unlink(index int) {

	o.entries = slices.Delete(o.entries, index, index+1)
}
func cleanupVisualMission(entry *visualMissionEntry) error {
	if entry.destroyFailure != nil {
		return entry.destroyFailure
	}
	if entry.destroyed {
		return errors.New("visual mission cleanup reached an already destroyed slot")
	}
	if entry.cleanupFailure != nil {
		return entry.cleanupFailure
	}
	entry.cleanupFailure = entry.value.cleanup()
	return entry.cleanupFailure
}
func destroyVisualMission(entry *visualMissionEntry) error {
	if entry.destroyFailure != nil {
		return entry.destroyFailure
	}
	if entry.destroyed {
		return errors.New("visual mission destructor reached an already destroyed slot")
	}
	entry.destroyFailure = entry.value.destroy()
	if entry.destroyFailure != nil {
		return entry.destroyFailure
	}
	entry.destroyed = true
	return nil
}

func (o *visualMissionOwner) update(delta float32) error {
	if err := o.beginWalk(); err != nil {
		return err
	}
	defer func() { o.walking = false }()
	for _, entry := range o.entries {
		if entry.destroyed {
			return errors.New("visual mission update reached a destroyed slot")
		}
		if entry.initFailure != nil {
			return entry.initFailure
		}
		if entry.updateFailure != nil {
			return entry.updateFailure
		}
		entry.updateFailure = entry.value.update(delta)
		if entry.updateFailure != nil {
			return entry.updateFailure
		}
	}
	for index := 0; index < len(o.entries); {
		entry := o.entries[index]
		if !entry.value.expired() {
			index++
			continue
		}
		if err := cleanupVisualMission(entry); err != nil {
			return err
		}
		if err := destroyVisualMission(entry); err != nil {
			return err
		}
		o.unlink(index)
	}
	return nil
}

func (o *visualMissionOwner) remove(unit missionUnit) error {
	if err := o.beginWalk(); err != nil {
		return err
	}
	defer func() { o.walking = false }()
	for index := 0; index < len(o.entries); {
		entry := o.entries[index]
		if entry.destroyed {
			return errors.New("visual mission removal reached a destroyed slot")
		}
		if !entry.value.contains(unit) {
			index++
			continue
		}
		if err := cleanupVisualMission(entry); err != nil {
			return err
		}
		if err := destroyVisualMission(entry); err != nil {
			return err
		}
		o.unlink(index)
	}
	return nil
}

func (o *visualMissionOwner) clear(cleanup bool) error {
	if err := o.beginWalk(); err != nil {
		return err
	}
	defer func() { o.walking = false }()
	for _, entry := range o.entries {
		if entry.destroyed {
			if cleanup {
				return errors.New("visual mission Clear reached a destroyed prefix")
			}
			continue
		}
		if cleanup {
			if err := cleanupVisualMission(entry); err != nil {
				return err
			}
		}
		if err := destroyVisualMission(entry); err != nil {
			return err
		}
	}
	o.entries = nil
	return nil
}
