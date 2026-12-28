// SPDX-License-Identifier: MIT
package nap

type currentFloatKeyLoad struct {
	phase    string
	buffer   *KFTrack
	keyWords uint8
	derived  []currentFloatTCB
	known    []uint8
}

func loadCurrentPhysicalFloatData(r *kfReader, d *currentKeyData) (*KFTrack, error) {
	if d == nil || d.life.kind != "NiFloatData" || d.life.terminal || d.life.snapshot || d.loaded || d.pending != nil {
		return nil, unsupportedCurrent("physical FloatData Load requires its fresh factory receiver")
	}
	count := r.word()
	if r.err != nil {
		return nil, r.err
	}
	if count == 0 {
		d.loaded = true
		return &d.track, nil
	}
	mode := r.word()
	if r.err != nil {
		return nil, r.err
	}
	stride, err := currentKeyDataStride("NiFloatData", mode)
	if err != nil {
		return nil, err
	}
	d.stride, d.strideKnown = stride, true
	frame := &currentFloatKeyLoad{phase: "load", buffer: &KFTrack{Mode: mode}}
	d.pending = &currentTransformKeyLoad{component: "NiFloatData", count: count, mode: mode, floating: frame}
	for index := uint32(0); index < count; index++ {
		frame.buffer.Keys = append(frame.buffer.Keys, KFKey{})
		key := &frame.buffer.Keys[len(frame.buffer.Keys)-1]
		frame.keyWords = 0
		fields := []*float32{&key.Time, &key.Value[0]}
		if mode == 2 {
			fields = append(fields, &key.In[0], &key.Out[0])
		}
		if mode == 3 {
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
	if mode == 3 {
		if err := fillCurrentFloatTCB(frame.buffer.Keys, &frame.derived, &frame.known); err != nil {
			return nil, err
		}
	}

	frame.phase = "install"
	d.track = *frame.buffer
	d.floatTCB = frame.derived
	d.floatTCBKnown = frame.known
	d.payloadPresent, d.loaded = true, true
	d.pending = nil
	return &d.track, nil
}
