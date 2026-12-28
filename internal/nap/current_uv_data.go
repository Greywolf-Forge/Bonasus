// SPDX-License-Identifier: MIT
package nap

import "slices"

type currentUVData struct {
	life    currentAnimationLifetime
	record  int
	groups  [4]currentUVKeys
	cache   [4]float32
	loaded  bool
	pending *currentUVKeyLoad
}

type currentUVKeys struct {
	count         uint32
	mode          uint32
	buffer        *KFTrack
	stride        uint8
	freed         *bool
	floatTCB      []currentFloatTCB
	floatTCBKnown []uint8
}

type currentUVKeyLoad struct {
	group         int
	phase         string
	count, mode   uint32
	buffer        *KFTrack
	freed         *bool
	keyWords      uint8
	floatTCB      []currentFloatTCB
	floatTCBKnown []uint8
}

func newCurrentUVData() *currentUVData {
	return &currentUVData{life: currentAnimationLifetime{kind: "NiUVData"}, record: -1,
		cache: [4]float32{0, 0, 1, 1}}
}

func (d *currentUVData) retain() error {
	if d == nil {
		return nil
	}
	return d.life.retain()
}

func (d *currentUVData) release() error {
	if d == nil {
		return nil
	}
	return d.life.release(func() error {
		if d.pending != nil {
			return unsupportedCurrent("SOURCE UVData terminal cannot unwind a retained Load frame")
		}

		for d.life.phase < 4 {
			group := &d.groups[d.life.phase]
			if group.buffer != nil {
				if _, err := currentKeyDataStride("NiFloatData", group.mode); err != nil {
					return err
				}
				if group.freed == nil {
					return unsupportedCurrent("SOURCE UVData delete lacks its actual allocation lifetime")
				}
				*group.freed = true
			}
			d.life.phase++
		}
		d.life.retired = true
		return nil
	})
}

func (d *currentUVData) live() error {
	if d == nil || d.life.kind != "NiUVData" || d.life.snapshot || d.life.terminal {
		return unsupportedCurrent("CURRENT UV requires its live physical NiUVData receiver")
	}
	return nil
}

func (d *currentUVData) replace(group int, value currentUVKeys) error {
	old := &d.groups[group]
	if old.buffer != nil {
		if _, err := currentKeyDataStride("NiFloatData", old.mode); err != nil {
			return err
		}
		if old.freed == nil {
			return unsupportedCurrent("SOURCE UVData replacement lacks its old allocation lifetime")
		}
		*old.freed = true
	}
	if value.buffer == nil || value.count == 0 {
		*old = currentUVKeys{}
		return nil
	}
	*old = value
	return nil
}

func loadCurrentUVData(r *kfReader, d *currentUVData) (*[4]KFTrack, error) {
	if err := d.live(); err != nil {
		return nil, err
	}
	if d.loaded || d.pending != nil {
		return nil, unsupportedCurrent("SOURCE UVData Load cannot replay its reached receiver")
	}
	wire := new([4]KFTrack)
	frame := new(currentUVKeyLoad)
	d.pending = frame
	for index := range d.groups {
		*frame = currentUVKeyLoad{group: index, phase: "count"}
		frame.count = r.word()
		if r.err != nil {
			return nil, r.err
		}
		if frame.count == 0 {
			continue
		}
		frame.phase = "mode"
		frame.mode = r.word()
		if r.err != nil {
			return nil, r.err
		}
		frame.phase = "stride"
		stride, err := currentKeyDataStride("NiFloatData", frame.mode)
		if err != nil {
			return nil, err
		}
		d.groups[index].stride = stride
		frame.phase = "load"
		frame.buffer = &KFTrack{Mode: frame.mode}
		frame.freed = new(bool)
		for keyIndex := uint32(0); keyIndex < frame.count; keyIndex++ {
			frame.buffer.Keys = append(frame.buffer.Keys, KFKey{})
			key := &frame.buffer.Keys[len(frame.buffer.Keys)-1]
			frame.keyWords = 0
			fields := []*float32{&key.Time, &key.Value[0]}
			if frame.mode == 2 {
				fields = append(fields, &key.In[0], &key.Out[0])
			} else if frame.mode == 3 {
				fields = append(fields, &key.TCB[0], &key.TCB[1], &key.TCB[2])
			}
			for _, field := range fields {
				value := r.f()
				if r.err != nil {
					return nil, r.err
				}
				*field = value
				frame.keyWords++
			}
		}
		frame.phase = "fill"
		if frame.mode == 3 {
			if err := fillCurrentFloatTCB(frame.buffer.Keys, &frame.floatTCB, &frame.floatTCBKnown); err != nil {
				return nil, err
			}
		}
		frame.phase = "replace"
		if err := d.replace(index, currentUVKeys{count: frame.count, mode: frame.mode, buffer: frame.buffer,
			stride: stride, freed: frame.freed, floatTCB: frame.floatTCB, floatTCBKnown: frame.floatTCBKnown}); err != nil {
			return nil, err
		}
		wire[index] = *frame.buffer
	}
	d.loaded, d.pending = true, nil
	return wire, nil
}

func (m *currentAnimationSnapshot) uvData(d *currentUVData) *currentUVData {
	if d == nil {
		return nil
	}
	if copy := m.uvDatas[d]; copy != nil {
		return copy
	}
	copy := *d
	m.uvDatas[d] = &copy
	copy.life.references, copy.life.snapshot = 0, true
	for index := range copy.groups {
		old, group := &d.groups[index], &copy.groups[index]
		if old.freed != nil {
			freed := *old.freed
			group.freed = &freed
		}
		if old.buffer != nil {
			buffer := *old.buffer
			buffer.Keys = slices.Clone(old.buffer.Keys)
			group.buffer = &buffer
		}
		group.floatTCB = slices.Clone(old.floatTCB)
		group.floatTCBKnown = slices.Clone(old.floatTCBKnown)
	}
	if d.pending != nil {
		frame := *d.pending
		if frame.freed != nil {
			freed := *frame.freed
			frame.freed = &freed
		}
		if frame.buffer != nil {
			buffer := *frame.buffer
			buffer.Keys = slices.Clone(frame.buffer.Keys)
			frame.buffer = &buffer
		}
		frame.floatTCB = slices.Clone(d.pending.floatTCB)
		frame.floatTCBKnown = slices.Clone(d.pending.floatTCBKnown)
		copy.pending = &frame
	}
	return &copy
}
