// SPDX-License-Identifier: MIT
package fstring

import (
	"errors"
	"fmt"
)

type FormatBytes interface {
	ReadByteAt(offset int) (byte, error)
}
type ArgumentWords interface {
	Read32LE(offset int) (uint32, error)
}

type Bytes []byte

func (b Bytes) ReadByteAt(offset int) (byte, error) {
	if offset < 0 || offset >= len(b) {
		return 0, fmt.Errorf("FString format read outside span at %d", offset)
	}
	return b[offset], nil
}

type DWORDs []uint32

func (w DWORDs) Read32LE(offset int) (uint32, error) {
	if offset < 0 || offset%4 != 0 || offset/4 >= len(w) {
		return 0, fmt.Errorf("FString argument read outside span at %d", offset)
	}
	return w[offset/4], nil
}

type Writer func(destination Data, format FormatBytes, arguments ArgumentWords) (int32, error)

type FormatCall struct {
	state          callState
	owner          *Owner
	slot           *Slot
	format         FormatBytes
	arguments      ArgumentWords
	writer         Writer
	estimate       uint32
	argumentCursor int
	storage        *StorageCall
	destination    Data
	writerResult   int32
}

func (o *Owner) FormatHex(slot *Slot, format FormatBytes, arguments ArgumentWords, writer Writer) *FormatCall {
	return &FormatCall{owner: o, slot: slot, format: format, arguments: arguments, writer: writer}
}

func (c *FormatCall) Storage() *StorageCall {
	if c == nil {
		return nil
	}
	return c.storage
}

func (c *FormatCall) Run() error {
	if c == nil {
		return errors.New("FString format call is absent")
	}
	if c.state.entered {
		return c.state.previous()
	}
	c.state.entered = true
	c.state.err = c.run()
	c.state.finished = true
	return c.state.err
}

func nextHexToken(format FormatBytes, offset int) (literal byte, hexadecimal bool, next int, terminal bool, err error) {
	if format == nil {
		err = errors.New("FString format span is absent")
		return
	}
	b, e := format.ReadByteAt(offset)
	if e != nil {
		err = e
		return
	}
	if b == 0 {
		terminal = true
		next = offset
		return
	}
	if b >= 0x80 {
		err = fmt.Errorf("FString multibyte format at %d is outside admitted hex branch", offset)
		return
	}
	if b != '%' {
		literal = b
		next = offset + 1
		return
	}
	b, e = format.ReadByteAt(offset + 1)
	if e != nil {
		err = e
		return
	}
	switch b {
	case 'X':
		hexadecimal = true
	case '%':
		literal = '%'
	default:
		err = fmt.Errorf("FString conversion %%%c is outside admitted hex branch", b)
		return
	}
	next = offset + 2
	return
}

func (c *FormatCall) run() error {
	for offset := 0; ; {
		_, hex, next, end, err := nextHexToken(c.format, offset)
		if err != nil {
			return reached("estimate", err)
		}
		if end {
			break
		}
		if hex {
			c.estimate += 32
			c.argumentCursor += 4
		} else {
			c.estimate++
		}
		offset = next
	}
	if c.slot == nil {
		return ErrNull
	}
	initial := c.slot.Data
	state, err := initial.word(-12)
	if err != nil {
		return err
	}
	if state == 0 {
		capacity, err := initial.word(-8)
		if err != nil {
			return err
		}
		if int32(c.estimate) > int32(capacity) {
			oldLength, err := initial.word(-4)
			if err != nil {
				return err
			}
			if c.estimate == 0 {
				if oldLength != 0 {
					if err := initial.WriteAt(0, []byte{0}); err != nil {
						return err
					}
					if err := c.slot.Data.storeWord(-4, 0); err != nil {
						return err
					}
				}
			} else if int32(c.estimate) > 0 {
				c.storage = c.owner.Storage(c.slot, int32(((c.estimate+32)&^uint32(31))-1))
				if err := c.storage.Run(); err != nil {
					return err
				}
				if err := c.slot.Data.storeWord(-4, c.estimate); err != nil {
					return err
				}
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
	if c.writer == nil {
		return errors.New("FString formatter invocation is unbound")
	}

	c.writerResult, err = c.writer(c.destination, c.format, c.arguments)
	if err != nil {
		return reached("writer", err)
	}
	post := c.slot.Data
	state, err = post.word(-12)
	if err != nil {
		return err
	}
	if state != 0 {
		if err := post.storeWord(-12, 0); err != nil {
			return err
		}
		scan := c.slot.Data
		var b [1]byte
		var length uint32
		for {
			if err := scan.ReadAt(int(length), b[:]); err != nil {
				return err
			}
			if b[0] == 0 {
				break
			}
			length++
		}
		if err := scan.storeWord(-4, length); err != nil {
			return err
		}
	}
	return nil
}

func WriteHex(destination Data, format FormatBytes, arguments ArgumentWords) (int32, error) {
	if destination.IsNull() {
		return 0, errors.New("FString formatter reached NULL destination")
	}
	written, arg := 0, 0
	emit := func(b byte) error {
		if err := destination.WriteAt(written, []byte{b}); err != nil {
			return err
		}
		written++
		return nil
	}
	for offset := 0; ; {
		literal, hex, next, end, err := nextHexToken(format, offset)
		if err != nil {
			return int32(written), err
		}
		if end {
			break
		}
		if hex {
			if arguments == nil {
				return int32(written), errors.New("FString argument span is absent")
			}
			value, err := arguments.Read32LE(arg)
			if err != nil {
				return int32(written), err
			}
			arg += 4
			const digits = "0123456789ABCDEF"
			shift := 28
			for shift > 0 && value>>uint(shift) == 0 {
				shift -= 4
			}
			for ; shift >= 0; shift -= 4 {
				if err := emit(digits[(value>>uint(shift))&15]); err != nil {
					return int32(written), err
				}
			}
		} else if err := emit(literal); err != nil {
			return int32(written), err
		}
		offset = next
	}
	if err := destination.WriteAt(written, []byte{0}); err != nil {
		return int32(written), err
	}
	return int32(written), nil
}
