// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
)

type currentPhysicalLookAt struct {
	state              currentLookAtState
	flags              uint16
	aim                *plotCurrentAV
	rawName            *currentRawCString
	ownedName          []byte
	nameSize           uint32
	namePending        bool
	snapshotAimMissing bool
	children           [3]currentSourceRootSlot
}

func newCurrentLookAtInterpolator() *currentTransformInterpolator {
	p := &currentTransformInterpolator{life: currentAnimationLifetime{kind: "NiLookAtInterpolator"}, record: -1}
	pose := KFTransform{Translation: [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32},
		Rotation: [4]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}, Scale: -math.MaxFloat32}
	p.lookAt = &currentPhysicalLookAt{state: currentLookAtState{
		source:   &KFLookAtInterpolator{Target: -1, Translation: -1, Roll: -1, Scale: -1, Pose: pose},
		physical: p, value: pose, last: -math.MaxFloat32, target: -1}}
	return p
}

func (p *currentTransformInterpolator) destroyLookAt() error {
	v := p.lookAt
	if p.life.phase == 0 {
		if err := v.rawName.release(); err != nil {
			return err
		}
		v.rawName = nil
		v.observeRawName(false)
		p.life.phase = 1
	}
	for p.life.phase <= 3 {
		slot := 3 - int(p.life.phase)
		if err := v.children[slot].releaseMember(); err != nil {
			return err
		}
		p.life.phase++
	}
	p.life.retired = true
	return nil
}

func loadCurrentLookAtName(r *kfReader, source *nifRecordReader, v *currentPhysicalLookAt) (string, error) {
	if r == nil || source == nil || source.cursor == nil || source.sourceStream == nil || v == nil {
		return "", unsupportedCurrent("LookAt name Load lacks its actual SOURCE cursor/receiver")
	}
	if r.err != nil {
		return "", r.err
	}
	source.cursor.offset = r.offset
	fields := nifFields{r: source}
	value := fields.rawCStringAt(currentLookAtNameLocation{physical: v.state.physical, body: v}, v.observeRawName)
	r.offset, r.err = source.cursor.offset, fields.err
	return value, r.err
}

func currentLookAtChildKind(value currentSourceRootReference, slot int) bool {
	if value.isNull() {
		return true
	}
	if slot == 0 {
		return value.point3 != nil && isCurrentPhysicalPoint3Kind(value.point3.life.kind) &&
			value == (currentSourceRootReference{point3: value.point3})
	}
	return value.scalar != nil && value.scalar.floating != nil &&
		(value.scalar.life.kind == "NiFloatInterpolator" || value.scalar.life.kind == "NiBSplineCompFloatInterpolator") &&
		value == (currentSourceRootReference{scalar: value.scalar})
}

func (s *currentSourceStream) loadLookAtInterpolator(r *kfReader, source *nifRecordReader, p *currentTransformInterpolator) (*KFLookAtInterpolator, error) {
	if p == nil || p.lookAt == nil || p.life.kind != "NiLookAtInterpolator" {
		return nil, errors.New("SOURCE LookAt lost its physical factory receiver")
	}
	if r.version < 0x0a01006e {

		return nil, unsupportedCurrent("SOURCE physical LookAt Load is qualified from version 10.1.0.110")
	}
	v := p.lookAt
	wire := &KFLookAtInterpolator{Target: -1, Translation: -1, Roll: -1, Scale: -1}
	currentCompactSourceBytes(r, source, 2, func(raw []byte) error {
		var bits [2]byte
		binary.LittleEndian.PutUint16(bits[:], v.flags)
		copy(bits[:], raw)
		v.flags = binary.LittleEndian.Uint16(bits[:])
		return nil
	})
	if r.err != nil {
		return nil, r.err
	}
	wire.Flags = v.flags
	id := r.refRole("look-at-node")
	if r.err != nil {
		return nil, r.err
	}
	var aim *plotCurrentAV
	if id >= 0 {
		aim = s.records[id].av
		if aim == nil {
			return nil, unsupportedCurrent("SOURCE LookAt Aim lacks its actual AV receiver")
		}
	}
	v.aim, wire.Target = aim, id
	name, err := loadCurrentLookAtName(r, source, v)
	if err != nil {
		return nil, err
	}
	wire.TargetName = name
	pose := &v.state.value
	for _, target := range []*float32{&pose.Translation[0], &pose.Translation[1], &pose.Translation[2],
		&pose.Rotation[0], &pose.Rotation[1], &pose.Rotation[2], &pose.Rotation[3], &pose.Scale} {
		currentCompactSourceBytes(r, source, 4, func(raw []byte) error {
			storeCurrentCompactFloat(target, raw)
			return nil
		})
		if r.err != nil {
			return nil, r.err
		}
	}
	wire.Pose = *pose
	refs := []*int32{&wire.Translation, &wire.Roll, &wire.Scale}
	for j, role := range []string{"look-at-translation", "look-at-roll", "look-at-scale"} {
		id = r.refRole(role)
		if r.err != nil {
			return nil, r.err
		}
		child, err := s.sourceRootReference(-1, id)
		if err != nil {
			return nil, err
		}
		if !currentLookAtChildKind(child, j) {
			return nil, unsupportedCurrent("SOURCE LookAt child slot%d lacks its physical typed input", j)
		}
		if err = v.children[j].Set(child); err != nil {
			return nil, err
		}
		*refs[j] = id
	}
	v.state.source, p.loaded = wire, true
	return wire, nil
}

func (p *currentTransformInterpolator) bindPhysicalLookAt(lookup func(*currentRawCString) (*plotCurrentAV, error)) (bool, error) {
	v, err := p.liveLookAtBody()
	if err != nil {
		return false, err
	}
	if v.aim != nil {
		v.state.bound = true
		return true, nil
	}
	if lookup == nil {
		return false, errors.New("physical LookAt lacks its named palette receiver")
	}
	aim, err := lookup(v.rawName)
	if err != nil {
		return false, err
	}
	if aim == nil {

		if !p.life.terminal && !p.life.retired && p.lookAt == v {
			v.state.bound = true
		}
		return false, nil
	}
	fresh, err := p.liveLookAtBody()
	if err != nil {
		return false, err
	}
	if fresh != v {
		return false, unsupportedCurrent("LookAt binding lost its captured physical receiver")
	}
	v.aim, v.state.bound = aim, true
	return true, nil
}
