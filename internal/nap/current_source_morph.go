// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

func isCurrentPhysicalMorphSourceVersion(version uint32) bool {
	return version == 0x04020100 || version == 0x04020200 || isCurrentKFSourceVersion(version)
}

func (s *currentSourceStream) loadPhysicalMorphController(r *kfReader, c *currentTimeController) (*KFController, *KFGeomMorpherController, error) {
	if c == nil || c.morph == nil {
		return nil, nil, errors.New("SOURCE Morph Load lost its factory")
	}
	if !isCurrentPhysicalMorphSourceVersion(r.version) {
		return nil, nil, unsupportedCurrent("SOURCE Morph Load requires its qualified4.2.1/4.2.2/10.1/10.2/20 wire ABI")
	}
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, nil, err
	}
	c.clock.Flags, err = currentInterpControllerLoadFlags(r.version, c.clock.Flags, nil)
	if err != nil {
		return nil, nil, err
	}
	m := c.morph
	var flags uint16
	if r.version < 0x0a000102 {

		if !s.legacyControllerFlagsWritten {
			return nil, nil, unsupportedCurrent("SOURCE Morph Load lacks its reached legacy stream flags")
		}
		flags = (s.legacyControllerFlags >> 5) & 0x3f
	} else {
		flags = r.half()
		if r.err != nil {
			return nil, nil, r.err
		}
	}
	m.state.flags = flags
	ref := r.refRole("morph-data")
	if r.err != nil {
		return nil, nil, r.err
	}
	m.dataRef = ref
	always := r.byte()
	if r.err != nil {
		return nil, nil, r.err
	}
	m.always = always != 0
	out := &KFGeomMorpherController{Flags: flags, Data: ref, AlwaysUpdate: always}
	if r.version >= 0x0a010068 {
		count := r.word()
		if r.err != nil {
			return nil, nil, r.err
		}
		for j := uint32(0); j < count; j++ {
			ref := r.refRole("morph-interpolator")
			if r.err != nil {
				return nil, nil, r.err
			}
			m.inputRefs = append(m.inputRefs, ref)
		}
		out.Interpolators = append([]int32(nil), m.inputRefs...)
	}
	m.clock = c.clock
	*c.state = newInlineState(c.clock)
	return wire, out, nil
}

func (s *currentSourceStream) linkPhysicalMorph(c *currentTimeController) error {
	m := c.morph
	geometry, err := m.physicalGeometry()
	if err != nil {
		return err
	}

	if s.version < 0x0a000110 && c.target != nil && geometry == nil {
		return unsupportedCurrent("SOURCE legacy Morph Time Link reaches NULL Geometry Data before MorphData")
	}
	linkCurrentMorphGeometry(s.version, geometry)
	var data *currentMorphData
	if m.dataRef != -1 {
		if m.dataRef < 0 || int(m.dataRef) >= len(s.records) {
			return errors.New("SOURCE Morph Data reference exceeds its table")
		}
		data = s.records[m.dataRef].morphData
		if data == nil || data.life == nil || data.life.terminal || !data.loaded {
			return unsupportedCurrent("SOURCE Morph Link requires its actual loaded MorphData")
		}
	}

	if err := m.setPhysicalData(data, c.target != nil); err != nil {
		return err
	}
	if c.target != nil {
		m.state.boundTarget = true
	}
	if s.version < 0x0a010068 && data != nil {
		for j, input := range data.scalars {
			if err := m.setPhysicalInput(uint16(j), CurrentInterpolatorReference{scalar: input}); err != nil {
				return err
			}
		}
	} else {
		for j, id := range m.inputRefs {
			var input *currentScalarInterpolator
			if id != -1 {
				if id < 0 || int(id) >= len(s.records) {
					return errors.New("SOURCE Morph input reference exceeds its table")
				}
				input = s.records[id].scalar
				if input == nil || input.life.kind != "NiFloatInterpolator" || input.life.terminal || !input.loaded {
					return unsupportedCurrent("SOURCE Morph Link requires its actual typed Float input")
				}
				if err := input.prepare(); err != nil {
					return err
				}
			}
			if err := m.setPhysicalInput(uint16(j), CurrentInterpolatorReference{scalar: input}); err != nil {
				return err
			}
		}
	}
	if s.version <= 0x0401000c && data != nil {
		return unsupportedCurrent("SOURCE Morph Link requires its legacy GuaranteeTimeRange suffix")
	}
	m.clock, m.linked = c.clock, true
	return nil
}

type currentMorphVectorLoad struct {
	target     int
	values     [][3]float32
	knownBytes int
}

func (s *currentSourceStream) loadPhysicalMorphData(r *kfReader, d *currentMorphData) (*KFMorphData, error) {
	if d == nil || d.life == nil || d.life.terminal || d.loaded {
		return nil, errors.New("SOURCE MorphData Load lost its exact factory")
	}
	if !isCurrentPhysicalMorphSourceVersion(r.version) {
		return nil, unsupportedCurrent("SOURCE MorphData requires its qualified4.2.2/10.1/10.2/20 wire ABI")
	}
	count := r.word()
	if r.err != nil {
		return nil, r.err
	}
	d.targetCount = count
	vertices := r.word()
	if r.err != nil {
		return nil, r.err
	}
	d.source.VertexCount = vertices
	relative := r.byte()
	if r.err != nil {
		return nil, r.err
	}
	d.relative, d.source.RelativeTargets = relative == 1, relative
	if uint64(count)*16+4 > math.MaxUint32 || uint64(vertices)*12 > math.MaxUint32 {
		return nil, unsupportedCurrent("SOURCE MorphData allocation size reaches DWORD overflow")
	}

	d.arrayPresent = true
	d.source.Targets = make([]KFMorphTarget, int(count))
	d.weights, d.names = make([]float32, int(count)), make([]currentMorphTargetName, int(count))
	d.inputs, d.scalars = make([]*currentFloatState, int(count)), make([]*currentScalarInterpolator, int(count))
	d.targetLife = make([]currentPhysicalMorphTarget, int(count))

	fields := nifFields{r: &nifRecordReader{cursor: &r.nifPayload, sourceStream: s, version: r.version}}
	for j := range d.source.Targets {
		target, life := &d.source.Targets[j], &d.targetLife[j]
		if r.version < 0x0a010068 {
			start := r.offset
			keyCount, mode := r.word(), r.word()
			if r.err != nil {
				return nil, r.err
			}
			if keyCount != 0 {
				d.pendingKeys = &currentTransformKeyLoad{component: "Morph Float", count: keyCount, mode: mode}
			}
			r.offset = start
			keys := r.morphKeys()
			if r.err != nil {
				return nil, r.err
			}
			target.Keys = keys
			if keyCount != 0 {

				prepared, err := prepareCurrentFloat(-1, currentBlendUnset, &target.Keys)
				if err != nil {
					return nil, err
				}
				input, err := newPhysicalMorphFloat(&target.Keys, prepared)
				if err != nil {
					return nil, err
				}
				if err = setCurrentScalarInput(&d.scalars[j], input); err != nil {
					return nil, err
				}
				d.inputs[j] = input.floating
				d.pendingKeys = nil

				if err = collapsePhysicalMorphFloat(input); err != nil {
					return nil, err
				}
			}
			target.Name = fmt.Sprintf("MT %d", int32(j))
			d.names[j] = currentMorphTargetName{value: target.Name, present: true}
			d.pendingVectors = &currentMorphVectorLoad{target: j, values: make([][3]float32, int(vertices))}
			for vertex := range d.pendingVectors.values {
				fields.sourceBytes(12, func(raw []byte) error {
					for axis := 0; axis < len(raw)/4; axis++ {
						d.pendingVectors.values[vertex][axis] = math.Float32frombits(binary.LittleEndian.Uint32(raw[axis*4:]))
					}
					d.pendingVectors.knownBytes += len(raw)
					return nil
				})
				if fields.err != nil {
					return nil, fields.err
				}
			}

			target.Vectors = d.pendingVectors.values
			life.vectorsPresent, life.vectorKnownBytes = true, d.pendingVectors.knownBytes
			d.pendingVectors = nil
		} else {
			target.Name = fields.extraString(false, func(value string, present, pending bool) {
				d.names[j], life.namePending = currentMorphTargetName{value: value, present: present}, pending
			})
			if fields.err != nil {
				return nil, fields.err
			}
			weight := r.f()
			if r.err != nil {
				return nil, r.err
			}
			target.Weight, d.weights[j] = weight, weight

			target.Vectors = make([][3]float32, int(vertices))
			life.vectorsPresent = true
			fields.sourceBytes(uint64(vertices)*12, func(raw []byte) error {
				for word := 0; word < len(raw)/4; word++ {
					target.Vectors[word/3][word%3] = math.Float32frombits(binary.LittleEndian.Uint32(raw[word*4:]))
				}
				life.vectorKnownBytes = len(raw)
				return nil
			})
			if fields.err != nil {
				return nil, fields.err
			}
		}
	}
	d.loaded = true
	return d.source, nil
}

func newPhysicalMorphFloat(keys *KFTrack, prepared *currentFloatSource) (*currentScalarInterpolator, error) {
	if keys == nil || len(keys.Keys) == 0 || prepared == nil {
		return nil, errors.New("physical Morph Float requires its completed nonempty Load/Fill")
	}
	stride, err := currentKeyDataStride("NiFloatData", keys.Mode)
	if err != nil {
		return nil, err
	}
	p, err := newCurrentScalarInterpolator("NiFloatInterpolator")
	if err != nil {
		return nil, err
	}
	data, err := newCurrentKeyData("NiFloatData")
	if err != nil {
		return nil, err
	}
	if err = p.data.Set(CurrentKeyDataReference{data: data}); err != nil {
		return p, err
	}
	data.track, data.loaded, data.payloadPresent = *keys, true, true
	data.stride, data.strideKnown = stride, true

	data.floatTCB = prepared.derived
	if keys.Mode == 3 {
		data.floatTCBKnown = make([]uint8, len(keys.Keys))
		if len(keys.Keys) > 1 {
			for j := range data.floatTCBKnown {
				data.floatTCBKnown[j] = 3
			}
		}
	}
	prepared.keys = &data.track
	p.floating.source, p.floating.key = prepared, 0
	p.loaded = true
	return p, nil
}

func collapsePhysicalMorphFloat(p *currentScalarInterpolator) error {
	keys, err := p.data.Borrow().Track()
	if err != nil {
		return err
	}
	if keys == nil || len(keys.Keys) == 0 {
		return nil
	}
	value, retained := currentMorphFloatPose(keys)
	if retained != nil {
		return nil
	}

	if err := p.data.Clear(); err != nil {
		return err
	}
	p.floating.value, p.wire.Scalar = value, value
	p.floating.source = &currentFloatSource{record: -1, value: value}
	return nil
}
