// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strings"
)

func (f *KFFile) ValidateSourceLinks() error {
	if f == nil {
		return fmt.Errorf("nil KF source")
	}

	lastTerminator := map[int32]int{}
	expect := func(owner int, role string, ref int32, kinds ...string) error {
		if ref == -1 {
			return nil
		}
		if ref < 0 || int64(ref) >= int64(len(f.Records)) {
			return fmt.Errorf("KF record %d %s reference %d outside records", owner, role, ref)
		}
		for _, kind := range kinds {
			if f.Records[ref].Type == kind {
				return nil
			}
		}
		return fmt.Errorf("KF record %d %s references %s, expected %s", owner, role, f.Records[ref].Type, strings.Join(kinds, " or "))
	}
	for i, r := range f.Records {
		if s := r.Sequence; s != nil {
			if e := expect(i, "text keys", s.Text, "NiTextKeyExtraData"); e != nil {
				return e
			}
			if e := expect(i, "manager", s.Manager, "NiControllerManager"); e != nil {
				return e
			}
			if e := expect(i, "string palette", s.Palette, "NiStringPalette"); e != nil {
				return e
			}
			if f.VersionCode >= 0x0a020000 {
				for j, b := range s.Blocks {
					if e := expect(i, fmt.Sprintf("block %d palette", j), b.Palette, "NiStringPalette"); e != nil {
						return e
					}
					for k, offset := range b.Offsets {
						if offset == 0xffff || offset == 0xffffffff {
							continue
						}
						if b.Palette < 0 {
							return fmt.Errorf("KF record %d block %d string %d has an offset without a palette", i, j, k)
						}
						p := f.Records[b.Palette].Palette
						if uint64(offset) >= uint64(len(p)) {
							return fmt.Errorf("KF record %d block %d string %d offset %d outside palette", i, j, k, offset)
						}
						last, seen := lastTerminator[b.Palette]
						if !seen {
							last = strings.LastIndexByte(p, 0)
							lastTerminator[b.Palette] = last
						}
						if int64(offset) > int64(last) {
							return fmt.Errorf("KF record %d block %d string %d lacks a palette terminator", i, j, k)
						}
					}
				}
			}
		}
		if m := r.Manager; m != nil {
			for j, ref := range m.Sequences {
				if e := expect(i, fmt.Sprintf("sequence %d", j), ref, "NiControllerSequence"); e != nil {
					return e
				}
			}
			if e := expect(i, "object palette", m.ObjectPalette, "NiDefaultAVObjectPalette"); e != nil {
				return e
			}
		}
		if p := r.Path; p != nil {
			if e := expect(i, "path data", p.Path, "NiPosData"); e != nil {
				return e
			}
			if e := expect(i, "path percentage", p.Percent, "NiFloatData"); e != nil {
				return e
			}
		}
		if p := r.Interpolator; p != nil && p.Spline == nil {
			var kinds []string
			switch r.Type {
			case "NiFloatInterpolator":
				kinds = []string{"NiFloatData"}
			case "NiBoolInterpolator", "NiBoolTimelineInterpolator":
				kinds = []string{"NiBoolData"}
			case "NiPoint3Interpolator":
				kinds = []string{"NiPosData"}
			case "NiTransformInterpolator":
				kinds = []string{"NiTransformData", "NiKeyframeData"}
			}
			if len(kinds) != 0 {
				if e := expect(i, "interpolator data", p.Data, kinds...); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

func ValidateNIFAnimationLinks(records []NIFRecordRange) error {
	f := KFFile{Records: make([]KFRecord, len(records))}
	for i, r := range records {
		if r.Animation != nil {
			f.Records[i] = *r.Animation
			if f.VersionCode == 0 {
				f.VersionCode = r.Animation.Version
			} else if f.VersionCode != r.Animation.Version {
				return fmt.Errorf("NIF animation record %d has inconsistent source version", i)
			}
		}
		f.Records[i].Type = r.Type
		if f.Records[i].Interpolator == nil {
			switch r.Type {
			case "NiFloatInterpolator":
				f.Records[i].Interpolator = r.FloatInterpolator
			case "NiPoint3Interpolator":
				f.Records[i].Interpolator = r.PointInterpolator
			case "NiTransformInterpolator":
				f.Records[i].Interpolator = r.TransformInterpolator
			case "NiBoolInterpolator", "NiBoolTimelineInterpolator":
				f.Records[i].Interpolator = r.BoolInput
			}
		}
	}
	return f.ValidateSourceLinks()
}
