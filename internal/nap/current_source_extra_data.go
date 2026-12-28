// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

func (r *nifRecordReader) currentExtraReceiver(kind string) (*CurrentExtraData, error) {
	if r.sourceStream == nil {
		return nil, nil
	}
	e := r.sourceStream.records[r.sourceRecord].extra
	if e == nil || e.current == nil || e.current.terminal || e.kind != kind {
		return nil, errors.New("SOURCE ExtraData Load lacks its actual factory receiver")
	}
	if r.version < 0x0500000b && (!currentLegacyExtraSourceVersion(r.version) ||
		(kind != "NiStringExtraData" && kind != "NiExtraData")) {
		return nil, unsupportedCurrent("SOURCE legacy typed ExtraData Load requires its exact receiver")
	}
	return e, nil
}

func (f *nifFields) extraString(interned bool, store func(string, bool, bool)) string {
	n := int32(f.word())
	if f.err != nil {
		return ""
	}
	if n <= 0 {
		if store != nil {
			store("", false, false)
		}
		return ""
	}
	if !interned && store != nil {
		store("", true, true)
	}
	raw := f.sourceBytes(uint64(n), func(value []byte) error {
		if !interned && store != nil {
			store(shaderCString(string(value)), true, true)
		}
		return nil
	})
	if f.err == nil && store != nil {
		store(shaderCString(string(raw)), true, false)
	}
	return string(raw)
}

func (r *nifRecordReader) readExtraRecord(kind string) error {
	e, err := r.currentExtraReceiver(kind)
	if err != nil {
		return err
	}
	f := nifFields{r: r}
	v := &NIFExtraData{Next: -1}
	r.sourceInfo().Extra = v
	store := func(fn func()) {
		if f.err == nil && e != nil {
			fn()
		}
	}
	legacyBase := currentLegacyExtraSourceVersion(r.version) && (kind == "NiStringExtraData" || kind == "NiExtraData")
	if legacyBase {

		v.Next = f.ref("extra-next")
		if f.err == nil && e != nil {
			r.sourceStream.records[r.sourceRecord].extraRefs = []int32{v.Next}
		}
		v.LegacyBytes = f.word()
		if f.err == nil && e != nil {
			r.sourceStream.records[r.sourceRecord].baseRead = true
		}
		if f.err == nil && kind == "NiExtraData" && v.LegacyBytes != 0 {

			if e != nil {
				return unsupportedCurrent("SOURCE legacy NiExtraData positive bytes require physical Binary replacement")
			}
			v.Binary = f.sourceBytes(uint64(v.LegacyBytes), nil)
		}
	} else if r.version < 0x0a000100 && e == nil {
		v.Next = f.ref("extra-next")
	} else {
		v.Name = f.extraName(e)
		r.name = v.Name
	}
	if f.err != nil {
		return f.err
	}
	switch kind {
	case "NiExtraData":
	case "NiIntegerExtraData":
		v.Integer = f.word()
		store(func() { e.value.Integer = v.Integer })
	case "NiBooleanExtraData":
		v.Boolean = f.byte()
		store(func() {
			e.value.Boolean = 0
			if v.Boolean != 0 {
				e.value.Boolean = 1
			}
		})
	case "NiColorExtraData":
		fields := []*float32{&v.Color.X, &v.Color.Y, &v.Color.Z, &v.Color.W}
		for index, field := range fields {
			*field = f.float()
			if f.err != nil {
				break
			}
			if e != nil {
				live := []*float32{&e.value.Color.X, &e.value.Color.Y, &e.value.Color.Z, &e.value.Color.W}
				*live[index] = *field
			}
		}
	case "NiFloatExtraData":
		v.Float = f.float()
		r.floatExtra = &v.Float
		store(func() { e.value.Float = v.Float })
	case "NiFloatsExtraData", "NiIntegersExtraData":

		integers := kind == "NiIntegersExtraData"
		n := f.word()
		store(func() {
			e.current.payloadCount, e.current.payloadPresent = n, n != 0
		})
		if f.err != nil {
			break
		}
		raw := f.sourceBytes(uint64(n)*4, func(raw []byte) error {
			if e != nil {
				e.current.payloadKnownBytes = uint64(len(raw))
				e.current.payloadTail = slices.Clone(raw[len(raw)/4*4:])
				if integers {
					e.value.Integers = extraDWORDs(raw)
				} else {
					e.value.Floats = extraFloats(raw)
				}
			}
			return nil
		})
		if integers {
			v.Integers = extraDWORDs(raw)
		} else {
			v.Floats = extraFloats(raw)
		}
	case "NiStringExtraData":
		if r.version <= 0x04020200 && !legacyBase {
			v.LegacyBytes = f.word()
		}
		v.Text = f.extraString(true, func(text string, present, pending bool) {
			if e != nil {
				if f.err = e.current.process.currentNames().load(&e.current.payloadName, currentNameLiteral(text, present)); f.err != nil {
					return
				}
				e.value.Text, e.current.payloadPresent, f.err = e.current.payloadName.value()
			}
		})
		r.extraString = v.Text
	case "NiStringsExtraData":
		f.stringsExtra(e, v)
	case "NiBinaryExtraData":
		n := f.word()
		store(func() { e.current.payloadCount, e.current.payloadPresent = n, n != 0 })
		v.Binary = f.sourceBytes(uint64(n), func(raw []byte) error {
			if e != nil {
				e.value.Binary = slices.Clone(raw)
				e.current.payloadKnownBytes = uint64(len(raw))
			}
			return nil
		})
	default:
		return unsupportedCurrent("SOURCE ExtraData reader %s is not qualified", kind)
	}
	if f.err == nil && e != nil {
		e.current.phase = "loaded"
	}
	return f.err
}

func (r *nifRecordReader) readCurrentTextKeyExtra() error {
	e, err := r.currentExtraReceiver("NiTextKeyExtraData")
	if err != nil {
		return err
	}
	start := r.cursor.offset
	f := nifFields{r: r}
	name := f.extraName(e)
	r.name = name
	n := f.word()
	if f.err != nil {
		return f.err
	}
	if n != 0 {
		e.current.pendingKeyCount = n
		if uint64(n)*8+4 > uint64(math.MaxUint32) {
			return unsupportedCurrent("TextKey allocation cookie/size wraps native DWORD")
		}
		e.current.pendingKeyOwners = newCurrentNameLocations(e.current.process.currentNames(), int(n))
		e.current.pendingKeys = make([]NIFTextKey, int(n))
	}
	var keys []NIFTextKey
	for j := uint32(0); j < n && f.err == nil; j++ {
		at := f.float()
		if f.err != nil {
			break
		}
		e.current.pendingKeys[j].Time = at
		text := f.extraString(true, func(value string, present, pending bool) {
			dst := &e.current.pendingKeyOwners[j]
			if f.err = dst.manager.load(dst, currentNameLiteral(value, present)); f.err != nil {
				return
			}
			value, _, f.err = dst.value()
			if f.err == nil {
				e.current.pendingKeys[j].Value = value
			}
		})
		keys = append(keys, NIFTextKey{Time: at, Value: text})
	}
	if f.err != nil {
		return f.err
	}
	if n != 0 {
		e.keys = e.current.pendingKeys
		e.current.keyOwners = e.current.pendingKeyOwners
		e.current.pendingKeyOwners = nil
		e.current.pendingKeys = nil
		e.current.pendingKeyCount = 0
		e.current.payloadPresent = true
		e.current.payloadCount = n
		e.current.textKeyCount = uint16(n)
	}
	e.current.phase = "loaded"
	r.textKeys = keys
	r.animation = &KFRecord{Type: "NiTextKeyExtraData", Version: r.version, Name: name, Text: keys,
		Start: uint32(start), End: uint32(r.cursor.offset)}
	return nil
}

func extraDWORDs(raw []byte) []uint32 {
	out := make([]uint32, len(raw)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(raw[i*4:])
	}
	return out
}

func extraFloats(raw []byte) []float32 {
	out := make([]float32, len(raw)/4)
	for i, bits := range extraDWORDs(raw) {
		out[i] = math.Float32frombits(bits)
	}
	return out
}
