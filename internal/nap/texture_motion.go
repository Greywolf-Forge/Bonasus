// SPDX-License-Identifier: MIT

package nap

type NIFTextureMotion struct {
	KFController
	ShaderMap    bool
	Slot, Member uint32
}

func (r *nifRecordReader) readTextureMotionRecord(kind string) error {
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}}
	ref := func(role string) int32 {
		if c.err != nil {
			return -1
		}
		r.cursor.offset = c.offset
		c.err = r.readRef(role)
		c.offset = r.cursor.offset
		if c.err != nil {
			return -1
		}
		return r.references[len(r.references)-1].Value
	}
	switch kind {
	case "NiTextureTransformController":
		t := NIFTextureMotion{}
		t.Next = ref("next")
		t.Flags = c.half()
		t.Frequency = c.f()
		t.Phase = c.f()
		t.Start = c.f()
		t.Stop = c.f()
		t.Target = ref("target")
		t.Interpolator = ref("interpolator")
		t.ShaderMap = c.byte() != 0
		t.Slot = c.word()
		t.Member = c.word()
		r.textureMotion = &t
	case "NiFloatInterpolator":
		r.floatInterpolator = &KFInterpolator{Scalar: c.f(), Data: ref("data")}
	case "NiFloatData":
		curve := c.keys(1, false)
		r.floatData = &curve
	}
	if c.err != nil {
		return c.err
	}
	r.cursor.offset = c.offset
	return nil
}
