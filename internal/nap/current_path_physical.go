// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

type currentPhysicalPath struct {
	flags                   uint16
	cursors                 [2]uint32
	path, percent           CurrentKeyDataSlot
	cache                   *currentPathLengthCache
	totalLength             float32
	maxBankAngle, smoothing float32
	followAxis              int16
	linkMetric              float32
	bankDirection           int32
	lastUpdate58            float32
	pathRef, percentRef     int32
	refsRead                uint8
}

type currentPathLengthCache struct {
	values []float32
	freed  bool
}

func newCurrentPathInterpolator() *currentTransformInterpolator {
	p := &currentTransformInterpolator{
		life:   currentAnimationLifetime{kind: "NiPathInterpolator"},
		record: -1, last: -math.MaxFloat32,
	}
	p.value.Data = -1
	p.value.Pose = currentLegacyUnsetTransform()
	p.path = &currentPhysicalPath{flags: 3, totalLength: -1,
		bankDirection: 1, lastUpdate58: -math.MaxFloat32, pathRef: -1, percentRef: -1}
	return p
}

func (p *currentTransformInterpolator) destroyPath() error {
	v := p.path
	if p.life.phase == 0 {
		if err := v.path.Clear(); err != nil {
			return err
		}
		p.life.phase = 1
	}
	if p.life.phase == 1 {
		if err := v.percent.Clear(); err != nil {
			return err
		}
		p.life.phase = 2
	}
	if p.life.phase == 2 {
		if v.cache != nil {
			v.cache.freed = true
		}
		p.life.phase = 3
	}
	if p.life.phase == 3 {
		if err := v.percent.Release(); err != nil {
			return err
		}
		p.life.phase = 4
	}
	if p.life.phase == 4 {
		if err := v.path.Release(); err != nil {
			return err
		}
		p.life.phase = 5
	}
	p.life.retired = true
	return nil
}

func (s *currentSourceStream) loadPathInterpolator(r *kfReader, source *nifRecordReader, p *currentTransformInterpolator) (*KFPathInterpolator, error) {
	if p == nil || p.path == nil || p.life.kind != "NiPathInterpolator" {
		return nil, errors.New("SOURCE Path lost its physical factory receiver")
	}
	if err := p.path.loadFlags(r, source); err != nil {
		return nil, err
	}
	return p.loadPathMembers(r, source)
}

func (v *currentPhysicalPath) loadFlags(r *kfReader, source *nifRecordReader) error {
	currentCompactSourceBytes(r, source, 2, func(raw []byte) error {
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], v.flags)
		copy(b[:], raw)
		v.flags = binary.LittleEndian.Uint16(b[:])
		return nil
	})
	return r.err
}

func (p *currentTransformInterpolator) loadPathMembers(r *kfReader, source *nifRecordReader) (*KFPathInterpolator, error) {
	v := p.path
	var bank [4]byte
	currentCompactSourceBytes(r, source, 4, func(raw []byte) error {
		copy(bank[:], raw)
		return nil
	})
	if r.err != nil {
		return nil, r.err
	}
	v.bankDirection = int32(binary.LittleEndian.Uint32(bank[:]))
	for _, field := range []*float32{&v.maxBankAngle, &v.smoothing} {
		currentCompactSourceBytes(r, source, 4, func(raw []byte) error {
			storeCurrentCompactFloat(field, raw)
			return nil
		})
		if r.err != nil {
			return nil, r.err
		}
	}
	currentCompactSourceBytes(r, source, 2, func(raw []byte) error {
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], uint16(v.followAxis))
		copy(b[:], raw)
		v.followAxis = int16(binary.LittleEndian.Uint16(b[:]))
		return nil
	})
	if r.err != nil {
		return nil, r.err
	}
	id := r.refRole("path-data")
	if r.err != nil {
		return nil, r.err
	}
	v.pathRef, v.refsRead = id, v.refsRead|1
	id = r.refRole("percent-data")
	if r.err != nil {
		return nil, r.err
	}
	v.percentRef, v.refsRead = id, v.refsRead|2
	p.loaded = true
	return &KFPathInterpolator{Flags: v.flags, BankDirection: v.bankDirection,
		MaxBankAngle: v.maxBankAngle, Smoothing: v.smoothing, FollowAxis: v.followAxis,
		Path: v.pathRef, Percent: v.percentRef}, nil
}

func (s *currentSourceStream) linkPathInterpolator(record int) error {
	e := &s.records[record]
	p := e.interpolator
	if p == nil || p.path == nil || !p.loaded || p.life.terminal || p.life.snapshot {
		return unsupportedCurrent("SOURCE Path Link lacks its completed live physical Load")
	}
	if err := s.linkPathMembers(p); err != nil {
		return err
	}
	e.linked = true
	return nil
}

func (s *currentSourceStream) linkPathMembers(p *currentTransformInterpolator) error {
	return p.linkPathData(s.keyDataForRecord)
}

func (p *currentTransformInterpolator) linkPathData(resolve func(int32) (CurrentKeyDataReference, error)) error {
	v := p.path
	if v.refsRead&1 == 0 {
		return errors.New("SOURCE Path Link lacks Path reference")
	}
	ref, err := resolve(v.pathRef)
	if err != nil {
		return err
	}
	if err = v.path.Set(ref); err != nil {
		return err
	}
	if v.refsRead&2 == 0 {
		return errors.New("SOURCE Path Link lacks Percent reference")
	}
	ref, err = resolve(v.percentRef)
	if err != nil {
		return err
	}
	if err = v.percent.Set(ref); err != nil {
		return err
	}
	v.flags |= 1
	if v.flags&0x10 != 0 && v.flags&1 != 0 {
		value, err := p.pathLength()
		if err != nil {
			return err
		}
		v.totalLength = float32(value)
		v.flags &^= 1
	}
	d := v.path.data
	if d != nil {
		if d.life.terminal || d.life.snapshot {
			return unsupportedCurrent("SOURCE Path Link reached unavailable Data header")
		}
		if len(d.track.Keys) != 0 {
			value, err := currentPathLinkMetric(d)
			if err != nil {
				return err
			}
			v.linkMetric = float32(value)
		}
	}
	return nil
}

func (p *currentTransformInterpolator) pathLength() (float64, error) {
	if p == nil || p.path == nil || p.life.terminal || p.life.snapshot {
		return 0, unsupportedCurrent("Path length lacks its live physical receiver")
	}
	v := p.path
	if !(v.totalLength < 0) {
		return float64(v.totalLength), nil
	}
	var count uint32
	if d := v.path.data; d != nil {
		if d.life.terminal || d.life.snapshot {
			return 0, unsupportedCurrent("Path length reached unavailable Data count")
		}
		if uint64(len(d.track.Keys)) > math.MaxUint32 {
			return 0, unsupportedCurrent("Path key count exceeds its physical DWORD")
		}
		count = uint32(len(d.track.Keys))
	}
	if v.cache != nil {
		v.cache.freed = true
	}

	allocationBytes := count * uint32(4)
	v.cache = &currentPathLengthCache{values: make([]float32, int(allocationBytes/4))}
	if len(v.cache.values) == 0 {
		return 0, unsupportedCurrent("path distance cache has no first entry")
	}
	v.cache.values[0] = 0
	for i := uint32(0); i < count-1; i++ {
		length, err := p.pathSegment(i, i+1, 1)
		if err != nil {
			return 0, err
		}
		cache := v.cache
		if cache == nil || cache.freed || uint64(i)+1 >= uint64(len(cache.values)) {
			return 0, unsupportedCurrent("cumulative path distance storage is missing")
		}
		cache.values[i+1] = float32(currentX87Add(length, float64(cache.values[i])))
	}

	v.totalLength = v.cache.values[count-1]
	return float64(v.totalLength), nil
}

func (p *currentTransformInterpolator) snapshotPath(old *currentTransformInterpolator, m *currentAnimationSnapshot) {
	v := *old.path
	p.path = &v
	v.path.data = m.keyData.Reference(old.path.path.Borrow()).data
	v.percent.data = m.keyData.Reference(old.path.percent.Borrow()).data
	if old.path.cache != nil {
		cache := *old.path.cache
		cache.values = slices.Clone(cache.values)
		v.cache = &cache
	}
}
