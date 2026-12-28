// SPDX-License-Identifier: MIT
package fstring

type WideNarrowPointerCall struct {
	state       callState
	owner       *WideOwner
	slot        *WideSlot
	source      Allocation
	sourceAt    int
	borrow      BorrowMultibyteConversionState
	byteLength  uint32
	query       *MultibyteToWideCall
	resize      *WideResizeCall
	writer      *MultibyteToWideCall
	destination WideData
	post        WideData
	queryResult uint32
	writeResult uint32
}

func (o *WideOwner) NarrowPointer(slot *WideSlot, source Allocation, byteOffset int, borrow BorrowMultibyteConversionState) *WideNarrowPointerCall {
	return &WideNarrowPointerCall{owner: o, slot: slot, source: source, sourceAt: byteOffset, borrow: borrow}
}

func (c *WideNarrowPointerCall) Resize() *WideResizeCall {
	if c == nil {
		return nil
	}
	return c.resize
}

func (c *WideNarrowPointerCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, c.run)
}

func (c *WideNarrowPointerCall) run() error {
	if c.slot == nil {
		return ErrNull
	}
	empty, err := c.owner.empty()
	if err != nil {
		return err
	}
	c.slot.Data = empty
	if c.source == nil {
		return nil
	}
	for {
		value, err := multibyteByte(c.source, c.sourceAt+int(c.byteLength))
		if err != nil {
			return err
		}
		if value == 0 {
			break
		}
		c.byteLength++
	}
	if int32(c.byteLength) < 0 {
		return nil
	}
	c.query = NewMultibyteToWideCall(WideData{}, c.source, c.sourceAt, c.byteLength, c.borrow)
	c.queryResult, err = c.query.Run()
	if err != nil {
		return err
	}
	c.resize = c.owner.Resize(c.slot, int32(c.queryResult))
	if err := c.resize.Run(); err != nil {
		return err
	}
	c.destination = c.slot.Data
	c.writer = NewMultibyteToWideCall(c.destination, c.source, c.sourceAt, c.byteLength, c.borrow)
	c.writeResult, err = c.writer.Run()
	if err != nil {
		return err
	}

	c.post = c.slot.Data
	length, err := c.post.Length()
	if err != nil {
		return err
	}
	return c.post.zero(int(length) * 2)
}
