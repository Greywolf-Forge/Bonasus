// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"io"
)

type NIFFxWidget struct {
	UnknownByte uint8
	UnknownData [292]byte
	Modern      *NIFFxWidgetModern

	ButtonVersionBits *uint32
	Radio             *NIFFxRadioButton
}

type NIFFxWidgetModern struct {
	VersionBits  uint32
	UnknownWord  uint32
	UnknownBytes [2]byte
	ActionIDs    [20]int32
	KFMPath      [256]byte
}

type NIFFxRadioButton struct {
	Unknown [3]uint32
	Buttons []int32
	Modern  *NIFFxRadioButtonModern
}

type NIFFxRadioButtonModern struct {
	CheckBoxVersionBits uint32
	RadioVersionBits    uint32
}

func (r *nifRecordReader) readFxWidget(kind string) (*NIFFxWidget, error) {
	if r.version != 0x0a000100 && r.version != 0x0a010000 {
		return nil, fmt.Errorf("%s has no established layout for NIF %08x", kind, r.version)
	}
	if kind != "FxWidget" && kind != "FxButton" && kind != "FxRadioButton" {
		return nil, fmt.Errorf("unknown Firaxis widget type %q", kind)
	}
	if err := r.readNiNode(); err != nil {
		return nil, err
	}
	var v NIFFxWidget
	var err error
	if r.version == 0x0a000100 {
		if v.UnknownByte, err = r.cursor.u8(); err != nil {
			return nil, err
		}
		raw, err := r.cursor.take(len(v.UnknownData))
		if err != nil {
			return nil, err
		}
		copy(v.UnknownData[:], raw)
	} else {
		m := &NIFFxWidgetModern{}
		if m.VersionBits, err = r.cursor.u32(); err != nil {
			return nil, err
		}
		if m.UnknownWord, err = r.cursor.u32(); err != nil {
			return nil, err
		}
		for i := range m.UnknownBytes {
			if m.UnknownBytes[i], err = r.cursor.u8(); err != nil {
				return nil, err
			}
		}
		for i := range m.ActionIDs {
			word, err := r.cursor.u32()
			if err != nil {
				return nil, err
			}
			m.ActionIDs[i] = int32(word)
		}
		raw, err := r.cursor.take(len(m.KFMPath))
		if err != nil {
			return nil, err
		}
		copy(m.KFMPath[:], raw)
		v.Modern = m
		if kind == "FxButton" {
			version, err := r.cursor.u32()
			if err != nil {
				return nil, err
			}
			v.ButtonVersionBits = &version
		}
	}
	if kind == "FxRadioButton" {
		q := &NIFFxRadioButton{}
		if v.Modern != nil {
			q.Modern = &NIFFxRadioButtonModern{}
			if q.Modern.CheckBoxVersionBits, err = r.cursor.u32(); err != nil {
				return nil, err
			}
		}
		for i := range q.Unknown {
			if q.Unknown[i], err = r.cursor.u32(); err != nil {
				return nil, err
			}
		}
		if q.Modern != nil {
			if q.Modern.RadioVersionBits, err = r.cursor.u32(); err != nil {
				return nil, err
			}
		}
		n, err := r.cursor.u32()
		if err != nil {
			return nil, err
		}
		if uint64(n)*4 > uint64(r.cursor.remaining()) {
			return nil, io.ErrUnexpectedEOF
		}
		q.Buttons = make([]int32, int(n))
		for i := range q.Buttons {
			if q.Buttons[i], err = r.referenceValue(fmt.Sprintf("fx_radio_button[%d]", i)); err != nil {
				return nil, err
			}
		}
		v.Radio = q
	}
	return &v, nil
}
