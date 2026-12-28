// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type currentRangeLODData struct {
	life                currentAnimationLifetime
	record              int
	center, worldCenter NIFVec3
	worldKnown, loaded  bool
	count               uint32
	allocation          *currentRangeLODAllocation
}
type currentRangeLODAllocation struct {
	values []currentRangeLODEntry
	freed  bool
}
type currentRangeLODEntry struct {
	near, far, worldNear, worldFar float32
	known                          uint8
}

func newCurrentRangeLODData(profile EffectConstructionProfile) *currentRangeLODData {

	return &currentRangeLODData{life: currentAnimationLifetime{kind: "NiRangeLODData"}, record: -1, center: profile.AVOrigin}
}
func (d *currentRangeLODData) physical() error {
	if d == nil || d.life.snapshot || d.life.terminal {
		return unsupportedCurrent("CURRENT RangeLODData requires its live physical receiver")
	}
	return nil
}
func (d *currentRangeLODData) retain() error {
	if d == nil {
		return nil
	}
	return d.life.retain()
}
func (d *currentRangeLODData) release() error {
	if d == nil {
		return nil
	}
	return d.life.release(func() error {
		if d.life.phase == 0 {
			if d.allocation != nil {
				d.allocation.freed = true
			}
			d.life.phase = 1
		}
		d.life.retired = true
		return nil
	})
}
func (d *currentRangeLODData) resize(count uint32) error {
	if err := d.physical(); err != nil {
		return err
	}
	if count == d.count {
		return nil
	}

	if count > ^uint32(0)/16 {
		return unsupportedCurrent("CURRENT RangeLODData allocation overflows its 32-bit byte size")
	}
	var next *currentRangeLODAllocation
	if count != 0 {
		next = &currentRangeLODAllocation{values: make([]currentRangeLODEntry, int(count))}
		if d.allocation != nil {
			if d.allocation.freed {
				return unsupportedCurrent("CURRENT RangeLODData resize reads freed storage")
			}
			copy(next.values, d.allocation.values)
		}
	}
	if d.allocation != nil {
		d.allocation.freed = true
	}
	d.allocation, d.count = next, count
	return nil
}
func (d *currentRangeLODData) entry(index uint32) (*currentRangeLODEntry, error) {
	if d.allocation == nil || d.allocation.freed || index >= d.count || uint64(index) >= uint64(len(d.allocation.values)) {
		return nil, unsupportedCurrent("CURRENT RangeLODData reached unavailable range storage at %d", index)
	}
	return &d.allocation.values[index], nil
}

func (d *currentRangeLODData) cloneNative(profile EffectConstructionProfile) (*currentRangeLODData, error) {
	if err := d.physical(); err != nil {
		return nil, err
	}
	if !d.loaded || d.life.references == 0 {
		return nil, unsupportedCurrent("native RangeLODData copy lacks its loaded source owner")
	}

	if d.count > ^uint32(0)/16 || d.count != 0 && (d.allocation == nil ||
		d.allocation.freed || uint64(len(d.allocation.values)) != uint64(d.count)) {
		return nil, unsupportedCurrent("native RangeLODData source has incomplete physical storage")
	}
	out := newCurrentRangeLODData(profile)
	out.center = d.center
	if err := out.resize(d.count); err != nil {
		return nil, err
	}
	if d.count != 0 {
		copy(out.allocation.values, d.allocation.values)
	}
	out.loaded = true
	return out, nil
}
func (d *currentRangeLODData) snapshot(memo map[*currentRangeLODData]*currentRangeLODData) *currentRangeLODData {
	if d == nil {
		return nil
	}
	if out := memo[d]; out != nil {
		return out
	}
	out := *d
	out.life = currentAnimationLifetime{kind: d.life.kind, snapshot: true}
	if d.allocation != nil {
		a := *d.allocation
		a.values = slices.Clone(a.values)
		out.allocation = &a
	}
	memo[d] = &out
	return &out
}

func (d *currentRangeLODData) updateWorld(world NIFTransformRaw) error {
	if err := d.physical(); err != nil {
		return err
	}
	if !d.loaded || d.life.references == 0 {
		return unsupportedCurrent("CURRENT RangeLODData World lacks its loaded owner")
	}
	return d.storeWorld(world)
}

func (d *currentRangeLODData) updateExecutionWorld(world NIFTransformRaw) error {
	if d == nil || !d.life.snapshot || !d.loaded {
		return unsupportedCurrent("Plot RangeLODData World requires its private loaded copy")
	}
	return d.storeWorld(world)
}

func (d *currentRangeLODData) storeWorld(world NIFTransformRaw) error {
	scaled := NIFVec3{
		X: float32(currentX87Mul(float64(world.Scale), float64(d.center.X))),
		Y: float32(currentX87Mul(float64(world.Scale), float64(d.center.Y))),
		Z: float32(currentX87Mul(float64(world.Scale), float64(d.center.Z))),
	}
	rotated := currentTextureMatrixVector(world.Rotation, scaled)
	x := float32(currentX87Add(float64(world.Translation.X), float64(rotated.X)))
	y := float32(currentX87Add(float64(world.Translation.Y), float64(rotated.Y)))
	z := currentX87Add(float64(world.Translation.Z), float64(rotated.Z))
	d.worldCenter = NIFVec3{x, y, float32(z)}
	d.worldKnown = true
	for j := uint32(0); j < d.count; j++ {
		v, err := d.entry(j)
		if err != nil {
			return err
		}
		if v.known&1 == 0 {
			return unsupportedCurrent("CURRENT RangeLODData World reached unknown authored near %d", j)
		}
		v.worldNear = float32(currentX87Mul(float64(world.Scale), float64(v.near)))
		v.known |= 4
		if v.known&2 == 0 {
			return unsupportedCurrent("CURRENT RangeLODData World reached unknown authored far %d", j)
		}
		v.worldFar = float32(currentX87Mul(float64(v.far), float64(world.Scale)))
		v.known |= 8
	}
	return nil
}

func (l *currentLODState) setData(value *currentRangeLODData) error {
	if err := l.finishDataRetain(); err != nil {
		return err
	}
	if l.data == value {
		return nil
	}
	if err := l.data.release(); err != nil {
		return err
	}
	l.data, l.dataRetainPending = value, value != nil
	return l.finishDataRetain()
}
func (l *currentLODState) finishDataRetain() error {
	if l.dataRetainPending {
		if err := l.data.retain(); err != nil {
			return err
		}
		l.dataRetainPending = false
	}
	return nil
}
func (s *currentSourceStream) constructRangeLOD(record int) error {
	d := newCurrentRangeLODData(s.issuer.ConstructionProfile())
	d.record = record
	if err := d.retain(); err != nil {
		return err
	}
	s.records[record].rangeLOD = d
	if err := d.retain(); err != nil {
		return err
	}
	return d.release()
}
func (r *nifRecordReader) readCurrentRangeLOD(f *nifFields, v *NIFLODSource) error {
	s := r.sourceStream
	if s == nil || s.closed || s.version != r.version || r.sourceRecord != s.loadIndex ||
		r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
		return errors.New("SOURCE RangeLODData Load lacks its reached table receiver")
	}
	d := s.records[r.sourceRecord].rangeLOD
	if err := d.physical(); err != nil {
		return err
	}
	if d.loaded || d.life.references == 0 {
		return errors.New("SOURCE RangeLODData Load has no fresh owned receiver")
	}

	if r.version < 0x0a010072 && !r.rangeGroupResolved {
		return unsupportedCurrent("SOURCE RangeLODData requires its legacy NiObject group resolution")
	}
	return d.load(f, v)
}

func (d *currentRangeLODData) load(f *nifFields, v *NIFLODSource) error {
	for _, dst := range []*float32{&d.center.X, &d.center.Y, &d.center.Z} {
		value := f.float()
		if f.err != nil {
			return f.err
		}
		*dst = value
	}
	v.Center = d.center
	count := f.word()
	if f.err != nil {
		return f.err
	}
	if err := d.resize(count); err != nil {
		return err
	}
	for j := uint32(0); j < count; j++ {
		value, err := d.entry(j)
		if err != nil {
			return err
		}
		near := f.float()
		if f.err != nil {
			return f.err
		}
		value.near, value.known = near, value.known|1
		far := f.float()
		if f.err != nil {
			return f.err
		}
		value.far, value.known = far, value.known|2
	}
	v.Ranges = make([]NIFLODRange, int(count))
	for j := range v.Ranges {
		x := d.allocation.values[j]
		v.Ranges[j] = NIFLODRange{x.near, x.far}
	}
	d.loaded = true
	return nil
}
