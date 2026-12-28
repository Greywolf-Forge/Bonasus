// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/gametext"
)

type ffontCharacterBuilder struct {
	owner       *fstring.WideOwner
	source      FFontProviderSource
	input       fstring.WideData
	target      int32
	accumulator fstring.WideSlot

	capacity       *fstring.WideCapacityCall
	assign         *fstring.WideAssignCall
	initialLength  uint32
	initialPadding *ffontCharacterPadding
	groups         []gametext.FontGroup
	groupIndex     int
	unitIndex      int
	append         *ffontCharacterAppend
	groupPadding   *ffontCharacterPadding

	phase    string
	entered  bool
	returned bool
	stopped  error
}

func newFFontCharacterBuilder(owner *fstring.WideOwner, input fstring.WideData, target int32, source FFontProviderSource) *ffontCharacterBuilder {
	return &ffontCharacterBuilder{owner: owner, input: input, target: target, source: source}
}

func (c *ffontCharacterBuilder) Run() error {
	if c == nil {
		return fstring.ErrNull
	}
	if c.stopped != nil {
		return c.stopped
	}
	if c.returned {
		return nil
	}
	if c.entered {
		return fstring.ErrActiveCall
	}
	c.entered = true
	if err := c.run(); err != nil {
		c.stopped = fmt.Errorf("FFont character builder %s: %w", c.phase, err)
		return c.stopped
	}
	c.returned = true
	return nil
}

func (c *ffontCharacterBuilder) run() error {
	c.phase = "capacity"
	c.capacity = c.owner.Capacity(&c.accumulator, int32(uint32(c.target)*2))
	if err := c.capacity.Run(); err != nil {
		return err
	}
	c.phase = "assign"
	c.assign = c.owner.Assign(&c.accumulator, c.input)
	if err := c.assign.Run(); err != nil {
		return err
	}

	c.phase = "initial-length"
	var err error
	c.initialLength, err = c.accumulator.Data.Length()
	if err != nil {
		return err
	}
	c.phase = "initial-padding"
	c.initialPadding = newFFontCharacterPadding(c.owner, &c.accumulator, int32(c.initialLength), c.target)
	if err := c.initialPadding.run(); err != nil {
		return err
	}
	c.phase = "groups"
	if c.source == nil {
		return fstring.ErrNull
	}

	c.groups, err = c.source.FontGroups()
	if err != nil {
		return err
	}
	for c.groupIndex < len(c.groups) {
		c.unitIndex = 0
		for c.unitIndex < len(c.groups[c.groupIndex].Units) {
			c.phase = "group-character"

			unit := c.groups[c.groupIndex].Units[c.unitIndex]
			c.append = &ffontCharacterAppend{owner: c.owner, accumulator: &c.accumulator, unit: unit}
			if err := c.append.run(); err != nil {
				return err
			}

			c.unitIndex++
			if err := c.append.resetCharacter(); err != nil {
				return err
			}
		}
		c.phase = "group-padding"

		count := int32(uint32(len(c.groups[c.groupIndex].Units)))
		target := int32(uint32(c.groups[c.groupIndex].Rows) * 25)
		c.groupPadding = newFFontCharacterPadding(c.owner, &c.accumulator, count, target)
		if err := c.groupPadding.run(); err != nil {
			return err
		}
		c.groupIndex++
	}
	c.phase = "returned"
	return nil
}

type ffontCharacterPadding struct {
	owner       *fstring.WideOwner
	accumulator *fstring.WideSlot
	current     int32
	target      int32
	remaining   int32
	append      *ffontCharacterAppend
	returned    bool
}

func newFFontCharacterPadding(owner *fstring.WideOwner, accumulator *fstring.WideSlot, current, target int32) *ffontCharacterPadding {
	return &ffontCharacterPadding{owner: owner, accumulator: accumulator, current: current, target: target}
}

func (c *ffontCharacterPadding) run() error {
	if c.target == 0 {

		q := int32(uint32(c.current)-1) / 25
		c.target = int32((uint32(q) + 2) * 25)
	}
	c.remaining = int32(uint32(c.target) - uint32(c.current))
	for c.remaining > 0 {
		c.append = &ffontCharacterAppend{owner: c.owner, accumulator: c.accumulator, unit: 0x00ff}
		if err := c.append.run(); err != nil {
			return err
		}
		c.remaining--
		if err := c.append.resetCharacter(); err != nil {
			return err
		}
	}
	c.returned = true
	return nil
}

type ffontCharacterAppend struct {
	owner            *fstring.WideOwner
	accumulator      *fstring.WideSlot
	unit             uint16
	character        fstring.WideSlot
	result           fstring.WideSlot
	characterCall    *fstring.WideCharacterCall
	concat           *fstring.WideConcatCall
	copy             *fstring.WideAssignCall
	resultRelease    *fstring.WideReleaseCall
	characterData    fstring.WideData
	characterRelease *fstring.WideReleaseCall
	phase            string
	returned         bool
}

func (c *ffontCharacterAppend) run() error {
	c.phase = "character"
	c.characterCall = c.owner.Character(&c.character, c.unit)
	if err := c.characterCall.Run(); err != nil {
		return err
	}
	c.phase = "concat"
	c.concat = c.owner.Concat(&c.result, c.accumulator, &c.character)
	if err := c.concat.Run(); err != nil {
		return err
	}
	c.phase = "copy"
	c.copy = c.owner.Copy(c.accumulator, &c.result)
	if err := c.copy.Run(); err != nil {
		return err
	}
	c.phase = "result-release"
	c.resultRelease = c.owner.Release(c.result.Data)
	if err := c.resultRelease.Run(); err != nil {
		return err
	}
	c.characterData = c.character.Data
	c.phase = "result-reset"
	empty, err := c.owner.NewSlot()
	if err != nil {
		return err
	}
	c.result.Data = empty.Data
	c.phase = "character-release"
	c.characterRelease = c.owner.Release(c.characterData)
	if err := c.characterRelease.Run(); err != nil {
		return err
	}
	return nil
}

func (c *ffontCharacterAppend) resetCharacter() error {
	c.phase = "character-reset"
	empty, err := c.owner.NewSlot()
	if err != nil {
		return err
	}
	c.character.Data = empty.Data
	c.phase = "returned"
	c.returned = true
	return nil
}
