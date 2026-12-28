// SPDX-License-Identifier: MIT
package fstring

type wideMove struct {
	source, destination WideData
	count, copied       uint32
	backward            bool
}

func (m *wideMove) run() error {
	if m.count == 0 {
		return nil
	}
	source, err := m.source.Address32()
	if err != nil {
		return err
	}
	destination, err := m.destination.Address32()
	if err != nil {
		return err
	}
	if source == destination {
		return nil
	}
	m.backward = destination > source && uint64(destination)-uint64(source) < uint64(m.count)
	var b [1]byte
	for m.copied < m.count {
		offset := m.copied
		if m.backward {
			offset = m.count - 1 - m.copied
		}
		if err := m.source.ReadAt(int(offset), b[:]); err != nil {
			return err
		}
		if err := m.destination.WriteAt(int(offset), b[:]); err != nil {
			return err
		}
		m.copied++
	}
	return nil
}

type wideAssignment uint8

const (
	wideAssignPointer wideAssignment = iota
	wideAssignSlot
	wideConstructCopy
)

type WideAssignCall struct {
	state                        callState
	owner                        *WideOwner
	slot, sourceSlot             *WideSlot
	kind                         wideAssignment
	source, destination, initial WideData
	length                       uint32
	resize                       *WideResizeCall
	move                         *wideMove
}

func (o *WideOwner) Assign(slot *WideSlot, source WideData) *WideAssignCall {
	return &WideAssignCall{owner: o, slot: slot, source: source, kind: wideAssignPointer}
}
func (o *WideOwner) Copy(slot, source *WideSlot) *WideAssignCall {
	return &WideAssignCall{owner: o, slot: slot, sourceSlot: source, kind: wideAssignSlot}
}
func (o *WideOwner) CopyConstruct(slot, source *WideSlot) *WideAssignCall {
	return &WideAssignCall{owner: o, slot: slot, sourceSlot: source, kind: wideConstructCopy}
}
func (c *WideAssignCall) Resize() *WideResizeCall {
	if c == nil {
		return nil
	}
	return c.resize
}
func (c *WideAssignCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, c.run)
}
func (c *WideAssignCall) run() error {
	if c.kind == wideConstructCopy {
		if c.slot == nil {
			return ErrNull
		}
		empty, err := c.owner.empty()
		if err != nil {
			return err
		}
		c.slot.Data = empty
		c.initial = empty
	}
	if c.kind == wideAssignPointer {
		if !c.source.IsNull() {
			for {
				unit, err := c.source.unit(int(c.length) * 2)
				if err != nil {
					return err
				}
				if unit == 0 {
					break
				}
				c.length++
			}
		}
	} else {
		if c.sourceSlot == nil {
			return ErrNull
		}
		c.source = c.sourceSlot.Data
		length, err := c.source.Length()
		if err != nil {
			return err
		}
		c.length = length
	}
	if int32(c.length) < 0 {
		return nil
	}
	if c.slot == nil {
		return ErrNull
	}
	if c.kind != wideConstructCopy {
		c.initial = c.slot.Data
	}
	same, err := sameWideAddress(c.source, c.initial)
	if err != nil {
		return err
	}
	if same {
		return nil
	}
	if c.length != 0 && !c.source.IsNull() {
		c.resize = c.owner.Resize(c.slot, int32(c.length))
		if err := c.resize.Run(); err != nil {
			return err
		}
		c.destination = c.slot.Data
		c.move = &wideMove{source: c.source, destination: c.destination, count: c.length * 2}
		if err := c.move.run(); err != nil {
			return err
		}
		post := c.slot.Data
		length, err := post.Length()
		if err != nil {
			return err
		}
		return post.zero(int(length) * 2)
	}

	length, err := c.initial.Length()
	if err != nil {
		return err
	}
	if length == 0 {
		return nil
	}
	if err := c.initial.zero(0); err != nil {
		return err
	}
	return c.slot.Data.storeWord(-4, 0)
}

type WideConcatCall struct {
	state                   callState
	owner                   *WideOwner
	output, left, right     *WideSlot
	local                   WideSlot
	copy                    *WideAssignCall
	resize                  *WideResizeCall
	outputCopy              *WideAssignCall
	release                 *WideReleaseCall
	localData, rightData    WideData
	leftLength, rightLength uint32
	move                    *wideMove
}

func (o *WideOwner) Concat(output, left, right *WideSlot) *WideConcatCall {
	return &WideConcatCall{owner: o, output: output, left: left, right: right}
}
func (c *WideConcatCall) Local() *WideSlot {
	if c == nil {
		return nil
	}
	return &c.local
}
func (c *WideConcatCall) InitialCopy() *WideAssignCall {
	if c == nil {
		return nil
	}
	return c.copy
}
func (c *WideConcatCall) Resize() *WideResizeCall {
	if c == nil {
		return nil
	}
	return c.resize
}
func (c *WideConcatCall) OutputCopy() *WideAssignCall {
	if c == nil {
		return nil
	}
	return c.outputCopy
}
func (c *WideConcatCall) Release() *WideReleaseCall {
	if c == nil {
		return nil
	}
	return c.release
}
func (c *WideConcatCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, c.run)
}
func (c *WideConcatCall) run() error {
	empty, err := c.owner.empty()
	if err != nil {
		return err
	}
	c.local.Data = empty
	c.copy = c.owner.Copy(&c.local, c.left)
	if err := c.copy.Run(); err != nil {
		return err
	}
	if c.right == nil {
		return ErrNull
	}
	c.rightData = c.right.Data
	c.localData = c.local.Data
	c.rightLength, err = c.rightData.Length()
	if err != nil {
		return err
	}
	c.leftLength, err = c.localData.Length()
	if err != nil {
		return err
	}
	if int32(c.rightLength) > 0 && int32(c.leftLength) >= 0 && !c.rightData.IsNull() {
		length := c.leftLength + c.rightLength
		if int32(length) > int32(c.leftLength) {
			c.resize = c.owner.Resize(&c.local, int32(length))
			if err := c.resize.Run(); err != nil {
				return err
			}
			c.localData = c.local.Data
			currentLength, err := c.localData.Length()
			if err != nil {
				return err
			}
			if err := c.localData.zero(int(currentLength) * 2); err != nil {
				return err
			}
		}
		c.move = &wideMove{source: c.rightData, destination: c.localData.Advance(int32(c.leftLength)), count: c.rightLength * 2}
		if err := c.move.run(); err != nil {
			return err
		}
	}
	c.outputCopy = c.owner.CopyConstruct(c.output, &c.local)
	if err := c.outputCopy.Run(); err != nil {
		return err
	}

	c.release = c.owner.Release(c.localData)
	return c.release.Run()
}
