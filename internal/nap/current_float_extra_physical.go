// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
	"strings"
)

type currentFloatExtraController struct {
	name        string
	namePresent bool
	nameOwner   currentNameOwner
	extra       currentSourceRootSlot
	released    bool
}

func (c *currentTimeController) bindPhysicalFloatExtra() error {
	if c == nil || c.floatExtra == nil || c.life.terminal || c.life.snapshot {
		return unsupportedCurrent("physical FloatExtra binding lacks its live controller")
	}
	if c.target != nil && c.propertyTarget != nil {
		return unsupportedCurrent("physical FloatExtra has two objects in its single Target slot")
	}
	var list *currentExtraList
	if c.propertyTarget != nil {
		if c.propertyTarget.terminal {
			return unsupportedCurrent("physical FloatExtra property Target is terminal")
		}
		list = &c.propertyTarget.extras
	} else if c.target != nil {
		if c.target.effectLifetime == nil || c.target.effectLifetime.terminal {
			return unsupportedCurrent("physical FloatExtra AV Target lacks its live ObjectNET")
		}
		list = &c.target.extras
	} else {
		return nil
	}
	if !list.physical || !list.linked || list.retiring || list.retired || list.issue != "" {
		return unsupportedCurrent("physical FloatExtra Target lacks its completed ObjectNET ExtraData array")
	}

	var next *CurrentExtraData
	if c.floatExtra.namePresent {
		next = list.findFloatExtra(sourceCString(c.floatExtra.name))
	}
	return c.floatExtra.extra.Set(currentSourceRootReference{extra: next})
}

func (c *currentTimeController) setPhysicalFloatExtraTarget(generic func() error) error {
	if c == nil || c.floatExtra == nil || c.life.terminal || c.life.snapshot {
		return unsupportedCurrent("physical FloatExtra SetTarget lacks its live controller")
	}
	if err := c.floatExtra.extra.Clear(); err != nil {
		return err
	}
	if generic == nil {
		return errors.New("physical FloatExtra SetTarget lacks its generic attachment callback")
	}
	if err := generic(); err != nil {
		return err
	}
	return c.bindPhysicalFloatExtra()
}

func (i *CurrentImport) samplePhysicalFloatExtra(id int32, caller float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiFloatExtraDataController" {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}
	c := ref.controller
	if i.managed != nil {
		if producer := i.managed.controllers[int(id)]; producer != nil {
			if producer.physical != c {
				return true, unsupportedCurrent("physical FloatExtra disagrees with its canonical producer")
			}
			return true, i.managed.samplePhysicalManagedFloatExtra(producer, caller)
		}
	}
	return true, i.updatePhysicalFloatExtra(c, caller, nil)
}

func (b *currentControllerBank) samplePhysicalManagedFloatExtra(producer *currentManagedController, caller float32) error {
	if b == nil || b.origin == nil || b.origin.tree == nil || producer == nil || producer.physical == nil {
		return unsupportedCurrent("physical FloatExtra lacks its existing controller bank")
	}
	c := producer.physical
	return b.origin.updatePhysicalFloatExtra(c, caller, func(input *trackBinding, at float32) (float32, bool, error) {
		if producer.bank != b || len(producer.targets) != 1 || producer.targets[0].blend != c.singleBlend ||
			input == nil || input.sourceInput.scalar == nil {
			return 0, false, unsupportedCurrent("physical FloatExtra lost its canonical Float producer")
		}
		if c.life.snapshot {
			if b.actor == nil {
				return 0, false, unsupportedCurrent("snapshot FloatExtra lacks its copied Actor Float bank")
			}
			if err := b.requireSnapshotSingleFloat(input); err != nil {
				return 0, false, err
			}
		}
		return b.sampleSequenceFloat(input, at)
	})
}

func (i *CurrentImport) updatePhysicalFloatExtra(c *currentTimeController, caller float32, sample currentBlendFloatSample) error {
	if i == nil || i.tree == nil || c == nil || c.life.terminal || c.life.kind != "NiFloatExtraDataController" ||
		c.floatExtra == nil || !c.loaded || !c.linked || c.state == nil {
		return unsupportedCurrent("physical FloatExtra Update requires its completed controller")
	}
	if c.life.snapshot {
		if err := i.requireSnapshotFloatExtraController(c); err != nil {
			return err
		}
	}
	poseHook := false
	if c.clock.Flags&0x20 != 0 {
		c.state.scaled = currentBlendUnset
	} else {
		_, changed, err := c.state.checkTime(c.clock, caller, i.tree.clock)
		if err != nil {
			return err
		}
		poseHook = !changed
	}
	if c.input == nil && c.scalar == nil && c.point3 == nil && c.singleBlend == nil {
		return nil
	}
	if c.input != nil || c.point3 != nil || c.scalar != nil && c.singleBlend != nil {
		return unsupportedCurrent("physical FloatExtra requires its actual Float input receiver")
	}
	if p := c.scalar; p != nil && (p.life.terminal || p.life.snapshot != c.life.snapshot || p.life.kind != "NiFloatInterpolator") {
		return unsupportedCurrent("physical FloatExtra reached an unqualified Float input")
	}
	if b := c.singleBlend; b != nil {
		if b.life == nil || b.life.terminal || b.life.snapshot != c.life.snapshot || b.life.kind != "NiBlendFloatInterpolator" {
			return unsupportedCurrent("physical FloatExtra reached an unqualified Float Blend")
		}
		if c.life.snapshot {
			if err := requireSnapshotSingleBlend(c, b); err != nil {
				return err
			}
		}
	}
	if poseHook {
		return nil
	}
	var value float32
	var valid bool
	var err error
	if p := c.scalar; p != nil {
		if !p.loaded || p.floating == nil || p.floating.source == nil {
			return unsupportedCurrent("physical FloatExtra reached an incomplete Float input")
		}
		if c.life.snapshot {
			if err = requireSnapshotPhysicalFloat(p, "FloatExtra"); err != nil {
				return err
			}
		}
		if _, err = p.data.Borrow().Track(); err != nil {
			return err
		}
		value, valid, err = p.floating.sample(c.state.scaled)
	} else {
		blend := c.singleBlend
		value, valid, err = blend.sampleFloat(c.state.scaled, func(input *trackBinding, at float32) (float32, bool, error) {
			if err := blend.requireSingleFloatInput(input, c.life.snapshot); err != nil {
				return 0, false, err
			}
			if sample == nil {
				return 0, false, unsupportedCurrent("physical FloatExtra populated Blend lacks its canonical Float sampler")
			}
			return sample(input, at)
		})
	}
	if err != nil || !valid {
		return err
	}
	if c.floatExtra.extra.value.isNull() {
		return nil
	}
	e, err := c.physicalFloatExtraPayload()
	if err != nil {
		return err
	}
	e.value.Float = value
	return nil
}

func (c *currentTimeController) physicalFloatExtraPayload() (*CurrentExtraData, error) {
	if c == nil || c.floatExtra == nil || c.floatExtra.extra.pendingRetain || c.floatExtra.released {
		return nil, unsupportedCurrent("physical FloatExtra cached member is unavailable")
	}
	ref := c.floatExtra.extra.value
	e := ref.extra
	if e == nil || ref != (currentSourceRootReference{extra: e}) || e.kind != "NiFloatExtraData" {
		return nil, unsupportedCurrent("physical FloatExtra +0C requires its actual FloatExtraData payload")
	}
	if c.life.snapshot {
		if e.current != nil {
			return nil, unsupportedCurrent("snapshot FloatExtra retains a live ExtraData owner")
		}
	} else if e.current == nil || e.current.terminal || e.current.references == 0 {
		return nil, unsupportedCurrent("physical FloatExtra lost its owning ExtraData reference")
	}
	return e, nil
}

func (i *CurrentImport) requireSnapshotFloatExtraController(c *currentTimeController) error {
	if c.life.references != 0 || i.sourceRoot != nil || i.controls == nil || i.controls.source == nil {
		return unsupportedCurrent("snapshot FloatExtra lacks its detached controller namespace")
	}
	ref, err := i.ControllerReference(c.record)
	if err != nil || ref.controller != c {
		return unsupportedCurrent("snapshot FloatExtra lost its copied owning chain")
	}
	for j := range i.controls.source.channels {
		ch := &i.controls.source.channels[j]
		if ch.physicalController != c {
			continue
		}
		if j >= len(i.controls.states) || c.state != &i.controls.states[j] {
			break
		}
		if p := c.scalar; p != nil && (p.floating == nil || ch.floatInput != p.floating.source ||
			i.controls.floats[int32(p.record)] != p.floating) {
			break
		}
		return nil
	}
	return unsupportedCurrent("snapshot FloatExtra lost its copied playback clock/input alias")
}

func loadPhysicalFloatExtraName(r *kfReader, c *currentTimeController) (string, error) {
	n := int32(r.word())
	if r.err != nil {
		return "", r.err
	}
	if n < 1 {
		if err := c.floatExtra.loadName("", false); err != nil {
			return "", err
		}
		return "", nil
	}
	if uint64(n) > uint64(r.remaining()) {
		r.err = io.ErrUnexpectedEOF
		return "", r.err
	}
	raw, err := r.take(int(n))
	if err != nil {
		r.err = err
		return "", err
	}
	name := string(raw)
	if err := c.floatExtra.loadName(name, true); err != nil {
		return "", err
	}
	return name, nil
}

func (l currentExtraList) findFloatExtra(name string) *CurrentExtraData {
	low, high := 0, len(l.slots)-1
	for low <= high {
		mid := low + (high-low)/2
		switch cmp := strings.Compare(l.slots[mid].name, name); {
		case cmp == 0:
			return l.slots[mid]
		case cmp < 0:
			low = mid + 1
		default:
			high = mid - 1
		}
	}
	return nil
}

func (f *currentFloatExtraController) loadName(value string, present bool) error {
	if f == nil {
		return unsupportedCurrent("FloatExtra name has no physical suffix")
	}
	if err := f.nameOwner.manager.load(&f.nameOwner, currentNameLiteral(value, present)); err != nil {
		return err
	}
	var err error
	f.name, f.namePresent, err = f.nameOwner.value()
	return err
}

type currentNativeNameReceiver interface{ currentNameProcess() *EffectIssuer }

func (c *nativeInlineCopy) currentNameProcess() *EffectIssuer { return c.process }
