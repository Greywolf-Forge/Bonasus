// SPDX-License-Identifier: MIT
package fstring

type WideCharacterCall struct {
	state        callState
	owner        *WideOwner
	slot         *WideSlot
	unit         uint16
	storage      *WideStorageCall
	destination  WideData
	lengthData   WideData
	length       uint32
	writerResult int32
}

func (o *WideOwner) Character(slot *WideSlot, unit uint16) *WideCharacterCall {
	return &WideCharacterCall{owner: o, slot: slot, unit: unit}
}

func (c *WideCharacterCall) Storage() *WideStorageCall {
	if c == nil {
		return nil
	}
	return c.storage
}

func (c *WideCharacterCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, c.run)
}

func (c *WideCharacterCall) run() error {
	if c.slot == nil {
		return ErrNull
	}
	empty, err := c.owner.empty()
	if err != nil {
		return err
	}
	c.slot.Data = empty

	current := c.slot.Data
	busy, err := current.word(-12)
	if err != nil {
		return err
	}
	if busy == 0 {
		capacity, err := current.Capacity()
		if err != nil {
			return err
		}
		if int32(capacity) < 1 {
			oldLength, err := current.Length()
			if err != nil {
				return err
			}
			c.storage = c.owner.Storage(c.slot, wideCapacity(1))
			if err := c.storage.Run(); err != nil {
				return err
			}
			if err := c.slot.Data.storeWord(-4, 1); err != nil {
				return err
			}
			if err := c.slot.Data.storeWord(-4, oldLength); err != nil {
				return err
			}
		}
		if err := c.slot.Data.storeWord(-12, 1); err != nil {
			return err
		}
		c.destination = c.slot.Data
	}

	if c.destination.IsNull() {
		return ErrNull
	}

	unit := [2]byte{byte(c.unit), byte(c.unit >> 8)}
	if err := c.destination.WriteAt(0, unit[:]); err != nil {
		return err
	}
	c.writerResult = 1
	if c.unit == 0xffff {
		c.writerResult = -1
	}

	if err := c.destination.WriteAt(2, []byte{0}); err != nil {
		return err
	}
	if err := c.destination.WriteAt(3, []byte{0}); err != nil {
		return err
	}

	post := c.slot.Data
	busy, err = post.word(-12)
	if err != nil {
		return err
	}
	if busy == 0 {
		return nil
	}
	if err := post.storeWord(-12, 0); err != nil {
		return err
	}
	c.lengthData = c.slot.Data
	for {
		unit, err := c.lengthData.unit(int(c.length) * 2)
		if err != nil {
			return err
		}
		if unit == 0 {
			break
		}
		c.length++
	}
	return c.lengthData.storeWord(-4, c.length)
}
