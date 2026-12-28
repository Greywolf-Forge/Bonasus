// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
)

type currentLegacySequenceSource struct {
	heads    []int32
	loadName *currentLegacySequenceName
	post     *currentLegacySequencePostLink
}
type currentLegacySequenceName struct {
	size           uint32
	bytes          []byte
	pending, freed bool
}
type currentLegacySequencePostLink struct {
	names                                        []*currentLegacySequenceName
	heads                                        []currentSourceRootSlot
	localHead                                    currentSourceRootSlot
	descriptor                                   currentSequenceDescriptor
	headHigh, headCount                          uint16
	cursor, converted, namesFreed, headsReleased int
	growth                                       *currentLegacySequenceGrowth
}
type currentLegacySequenceGrowth struct {
	blocks                                      []currentSequenceBlock
	descriptors                                 []currentSequenceDescriptor
	copied, blocksReleased, descriptorsReleased int
	blockPhase                                  uint8
	blocksFreed, descriptorsFreed               bool
}

func newCurrentLegacyStringPalette(capacity uint32) *currentStringPalette {
	p := newCurrentStringPalette()
	p.length = capacity
	if capacity != 0 {
		p.buffer = &currentStringPaletteBuffer{size: capacity, bytes: make([]byte, int(capacity)), read: true}
	}
	p.loaded, p.linked, p.postLinked = true, true, true
	return p
}

func appendCurrentSequencePalette(p *currentStringPalette, value string) (uint32, error) {
	if p == nil || p.life.terminal || p.life.snapshot || !p.loaded {
		return 0, unsupportedCurrent("legacy Sequence append has no live Palette")
	}
	value = sourceCString(value)
	if p.used > p.length || p.length != 0 && (p.buffer == nil || !p.buffer.read || p.buffer.freed || uint64(len(p.buffer.bytes)) != uint64(p.length)) {
		return 0, unsupportedCurrent("legacy Sequence Palette lacks its actual capacity/used buffer")
	}
	for offset := uint32(0); offset < p.used; {
		tail := p.buffer.bytes[offset:p.used]
		end := bytes.IndexByte(tail, 0)
		if end < 0 {
			return 0, unsupportedCurrent("legacy Palette dedup reached an unterminated entry")
		}
		if string(tail[:end]) == value {
			return offset, nil
		}
		offset += uint32(end) + 1
	}
	needed := uint64(p.used) + uint64(len(value)) + 1
	if needed > math.MaxUint32 {
		return 0, unsupportedCurrent("legacy Palette append exceeds its DWORD address domain")
	}
	if needed > uint64(p.length) {

		old, capacity := p.buffer, p.length*2
		fresh := &currentStringPaletteBuffer{size: capacity, bytes: make([]byte, int(capacity)), read: true}
		if capacity >= p.length && old != nil {
			copy(fresh.bytes, old.bytes)
		}
		if old != nil {
			old.freed = true
		}
		p.length, p.buffer = capacity, fresh
	}
	if needed > uint64(p.length) || p.buffer == nil {
		return 0, unsupportedCurrent("legacy Palette string still exceeds capacity after its one source growth")
	}
	offset := p.used
	p.buffer.bytes[offset] = 0
	copy(p.buffer.bytes[offset:], value)
	p.buffer.bytes[int(offset)+len(value)] = 0
	p.used = uint32(needed)
	return offset, nil
}

func (s *currentSourceStream) loadLegacyControllerSequence(r *kfReader, source *nifRecordReader, p *currentControllerSequence) (*KFSequence, error) {
	wire := &KFSequence{Text: -1, Manager: -1, Palette: -1}
	name, present, err := currentSequenceString(r)
	if err != nil {
		return nil, err
	}
	wire.Name = name
	if err := p.loadName(false, name, present); err != nil {
		return nil, err
	}
	name, present, err = currentSequenceString(r)
	if err != nil {
		return nil, err
	}
	wire.RootName = name
	if err := p.loadName(true, name, present); err != nil {
		return nil, err
	}
	wire.Text = r.refRole("text-keys")
	if r.err != nil {
		return nil, r.err
	}
	p.textRecord = wire.Text
	count := r.word()
	if r.err != nil {
		return nil, r.err
	}
	p.count, p.grow = uint16(count), 12
	p.blocks = make([]currentSequenceBlock, int(p.count))
	p.blocksAllocated = true
	for j := range p.blocks {
		p.blocks[j].blendIndex = 0xff
	}
	p.descriptors = make([]currentSequenceDescriptor, int(p.count))
	p.descriptorsAllocated = true
	for j := range p.descriptors {
		p.descriptors[j].offsets = [5]uint16{0xffff, 0xffff, 0xffff, 0xffff, 0xffff}
	}
	palette := newCurrentLegacyStringPalette(uint32(p.count) * 320)
	if err := p.palette.Set(currentSourceRootReference{stringPalette: palette}); err != nil {
		return nil, err
	}
	p.legacy = &currentLegacySequenceSource{heads: make([]int32, int(p.count))}
	for j := range p.legacy.heads {
		p.legacy.heads[j] = -1
	}
	wire.Blocks = make([]KFBlock, int(p.count))
	for j := range p.blocks {
		d, w := &p.descriptors[j], &wire.Blocks[j]
		w.Interpolator, w.Controller, w.Palette, w.BlendInterpolator = -1, -1, -1, -1
		if err := d.palette.Set(p.palette.value.root()); err != nil {
			return nil, err
		}

		size := int32(r.word())
		if r.err != nil {
			return nil, r.err
		}
		p.legacy.loadName = nil
		if size > 0 {
			temp := &currentLegacySequenceName{size: uint32(size), bytes: make([]byte, 0), pending: true}
			p.legacy.loadName = temp
			currentCompactSourceBytes(r, source, uint64(size), func(raw []byte) error {
				temp.bytes = append(temp.bytes, raw...)
				temp.pending = len(raw) != int(size)
				return nil
			})
			if r.err != nil {
				return nil, r.err
			}
			w.Names[0] = string(temp.bytes)
			offset, err := appendCurrentSequencePalette(palette, w.Names[0])
			if err != nil {
				return nil, err
			}
			d.offsets[0] = uint16(offset)
			temp.freed = true
		}
		head := r.refRole(fmt.Sprintf("block[%d].controller", j))
		if r.err != nil {
			return nil, r.err
		}
		p.legacy.heads[j], w.Controller = head, head
	}
	p.loaded = true
	return wire, nil
}

func (s *currentSourceStream) linkLegacyControllerSequence(p *currentControllerSequence) error {
	if p.legacy == nil || len(p.legacy.heads) != int(p.count) {
		return errors.New("legacy Sequence lost its queued head table")
	}
	for j, id := range p.legacy.heads {
		head, err := s.sourceRootReference(-1, id)
		if err != nil {
			return err
		}
		if err := p.blocks[j].controller.Set(head); err != nil {
			return err
		}
	}
	return nil
}

func (f *currentLegacySequencePostLink) setHead(index uint32, value currentSourceRootReference) error {
	if index >= uint32(len(f.heads)) {
		return nil
	}
	old := f.heads[index].value
	if index >= uint32(f.headHigh) {
		f.headHigh = uint16(index + 1)
		if !value.isNull() {
			f.headCount++
		}
	} else if value.isNull() && !old.isNull() {
		f.headCount--
	} else if !value.isNull() && old.isNull() {
		f.headCount++
	}
	return f.heads[index].Set(value)
}

func clearLegacySequenceBlock(block *currentSequenceBlock) error {
	if err := block.input.Clear(); err != nil {
		return err
	}
	if err := block.controller.Clear(); err != nil {
		return err
	}
	block.blend, block.blendIndex = nil, 0xff
	return nil
}

func growLegacySequence(p *currentControllerSequence, frame *currentLegacySequencePostLink) (bool, error) {
	if p.grow == 0 {
		return false, nil
	}
	count := int(p.count) + int(p.grow)
	f := &currentLegacySequenceGrowth{blocks: make([]currentSequenceBlock, count), descriptors: make([]currentSequenceDescriptor, count)}
	frame.growth = f
	for j := range f.blocks {
		f.blocks[j].blendIndex = 0xff
		f.descriptors[j].offsets = [5]uint16{0xffff, 0xffff, 0xffff, 0xffff, 0xffff}
	}
	for j := range f.blocks {
		if j < int(p.count) {
			if err := copyPhysicalSequenceBlock(&f.blocks[j], &p.blocks[j]); err != nil {
				return false, err
			}
			if err := copyPhysicalSequenceDescriptor(&f.descriptors[j], &p.descriptors[j]); err != nil {
				return false, err
			}
		} else if err := f.descriptors[j].palette.Set(p.palette.value.root()); err != nil {
			return false, err
		}
		f.copied++
	}
	for j := len(p.blocks) - 1; j >= 0; j-- {
		if err := p.blocks[j].controller.releaseMember(); err != nil {
			return false, err
		}
		f.blockPhase = 1
		if err := p.blocks[j].input.releaseMember(); err != nil {
			return false, err
		}
		f.blocksReleased++
		f.blockPhase = 0
	}
	f.blocksFreed = p.blocksAllocated
	for j := len(p.descriptors) - 1; j >= 0; j-- {
		if err := p.descriptors[j].palette.releaseMember(); err != nil {
			return false, err
		}
		f.descriptorsReleased++
	}
	f.descriptorsFreed = p.descriptorsAllocated
	p.count, p.blocks, p.descriptors = uint16(count), f.blocks, f.descriptors
	p.blocksAllocated, p.descriptorsAllocated = true, true
	frame.growth = nil
	return true, nil
}

func addLegacySequenceBlock(p *currentControllerSequence, frame *currentLegacySequencePostLink, input currentSourceRootReference, descriptor *currentSequenceDescriptor) (uint32, error) {
	index := 0
	for index < int(p.count) && !p.blocks[index].input.value.isNull() {
		index++
	}
	if index == int(p.count) {
		grown, err := growLegacySequence(p, frame)
		if err != nil {
			return 0xffff, err
		}
		if !grown {
			return 0xffff, nil
		}
	}
	if err := p.blocks[index].input.Set(input); err != nil {
		return 0xffff, err
	}
	if err := copyPhysicalSequenceDescriptor(&p.descriptors[index], descriptor); err != nil {
		return 0xffff, err
	}
	return uint32(index), nil
}

func buildLegacySequenceHead(p *currentControllerSequence, frame *currentLegacySequencePostLink, name string, head *currentTimeController) error {
	if head == nil || head.life.terminal {
		return unsupportedCurrent("legacy Sequence conversion requires its qualified live typed head")
	}
	single, controllerID := currentSourceRootReference{interpolator: head.input}, ""
	switch {
	case head.life.kind == "NiTransformController" || head.morph != nil:
	case head.life.kind == "NiVisController" || head.life.kind == "NiAlphaController":

		single = currentSourceRootReference{scalar: head.scalar}
	case head.life.kind == "NiMaterialColorController":

		single = currentSourceRootReference{point3: head.point3}
		controllerID = currentMaterialColorDescriptor(head.colorTarget)
	case head.texture != nil:
		name, err := currentTextureControllerDescriptor(head.texture.shader, head.texture.slot, head.texture.operation)
		if err != nil {
			return err
		}
		single, controllerID = currentSourceRootReference{scalar: head.scalar}, name
	default:
		return unsupportedCurrent("legacy Sequence conversion requires its qualified live typed head")
	}
	head.clock.Flags = (head.clock.Flags &^ 6) | uint16(p.cycle<<1)
	head.clock.Flags &^= 0x10
	head.clock.Frequency = p.frequency
	names, property, err := legacyKFNameParts(name)
	if err != nil {
		return err
	}
	count := 1
	if head.morph != nil {
		count = 0
		if head.morph.state.data != nil {
			count = int(uint16(head.morph.state.data.targetCount))
		}
	}
	for slot := 0; slot < count; slot++ {
		input, inputName := single, currentMorphTargetName{}
		if head.morph != nil {
			data := head.morph.state.data
			if slot >= len(data.names) || slot >= len(head.morph.ownedInputs) {
				return unsupportedCurrent("legacy Morph head lacks its actual indexed name/input")
			}
			inputName = data.names[slot]
			ref := head.morph.ownedInputs[slot]
			if ref.blend != nil || ref.transform != nil || ref.point3 != nil {
				return unsupportedCurrent("legacy Morph expansion requires its loaded Float input")
			}
			input = currentSourceRootReference{scalar: ref.scalar}
		}
		frame.descriptor = currentSequenceDescriptor{offsets: [5]uint16{0xffff, 0xffff, 0xffff, 0xffff, 0xffff}}
		if err := frame.descriptor.palette.Set(p.palette.value.root()); err != nil {
			return err
		}
		names[2], names[3], names[4] = head.life.kind, controllerID, inputName.value
		for field, present := range [5]bool{true, property, true, controllerID != "", inputName.present} {
			if !present {
				continue
			}
			offset, err := appendCurrentSequencePalette(p.palette.value.stringPalette, names[field])
			if err != nil {
				return err
			}
			frame.descriptor.offsets[field] = uint16(offset)
		}
		index, err := addLegacySequenceBlock(p, frame, input, &frame.descriptor)
		if err != nil {
			return err
		}
		if index != 0xffff {
			if err := p.blocks[index].controller.Set(currentSourceRootReference{controller: head}); err != nil {
				return err
			}
		}

		if err := frame.descriptor.palette.releaseMember(); err != nil {
			return err
		}
		frame.descriptor = currentSequenceDescriptor{}
		if index == 0xffff {
			return nil
		}
	}
	return nil
}

func postLinkLegacyControllerSequence(p *currentControllerSequence) error {
	if p.legacy == nil {
		return errors.New("legacy Sequence lacks its reached Load")
	}
	if p.legacy.post != nil {
		return unsupportedCurrent("legacy Sequence PostLink retains an unfinished caller frame")
	}
	p.start, p.stop = math.MaxFloat32, -math.MaxFloat32
	for j := 0; j < int(p.count); j++ {
		head := p.blocks[j].controller.value.controller
		if head == nil || head.life.terminal {
			return unsupportedCurrent("legacy Sequence timing reached a missing physical TimeController head")
		}
		if head.clock.Start < p.start {
			p.start = head.clock.Start
		}
		if head.clock.Stop > p.stop {
			p.stop = head.clock.Stop
		}
	}
	if p.start == math.MaxFloat32 && p.stop == -math.MaxFloat32 {
		p.start, p.stop = 0, 0
	}
	frame := &currentLegacySequencePostLink{names: make([]*currentLegacySequenceName, int(p.count)), heads: make([]currentSourceRootSlot, int(p.count))}
	p.legacy.post = frame
	for j := 0; j < len(frame.heads); j++ {
		name, present, err := physicalSequenceDescriptorString(&p.descriptors[j], 0)
		if err != nil {
			return err
		}
		if !present {
			return unsupportedCurrent("legacy Sequence PostLink reached its NULL name dereference")
		}
		frame.names[j] = &currentLegacySequenceName{size: uint32(len(name) + 1), bytes: append([]byte(name), 0)}
		p.descriptors[j].offsets = [5]uint16{0xffff, 0xffff, 0xffff, 0xffff, 0xffff}
		if err := frame.localHead.Set(p.blocks[j].controller.value.root()); err != nil {
			return err
		}
		if err := frame.setHead(uint32(j), frame.localHead.value); err != nil {
			return err
		}
		if err := frame.localHead.releaseMember(); err != nil {
			return err
		}
		frame.localHead = currentSourceRootSlot{}
		if err := clearLegacySequenceBlock(&p.blocks[j]); err != nil {
			return err
		}
		frame.cursor++
	}
	for j := 0; j < int(frame.headHigh); j++ {
		head := frame.heads[j].value.controller
		if j == 0 {
			p.cycle = uint32(head.clock.Flags>>1) & 3
			if p.cycle != 0 && p.cycle != 2 {
				p.cycle = 0
			}
			p.frequency = head.clock.Frequency
		}
		if err := buildLegacySequenceHead(p, frame, string(frame.names[j].bytes), head); err != nil {
			return err
		}
		frame.converted++
	}
	for _, name := range frame.names {
		if name != nil {
			name.freed = true
		}
		frame.namesFreed++
	}
	for j := len(frame.heads) - 1; j >= 0; j-- {
		if err := frame.heads[j].releaseMember(); err != nil {
			return err
		}
		frame.headsReleased++
	}
	p.legacy.post = nil
	return nil
}

func (m *currentAnimationSnapshot) legacySequence(source *currentLegacySequenceSource) *currentLegacySequenceSource {
	if source == nil {
		return nil
	}
	out := *source
	out.heads = slices.Clone(source.heads)
	cloneName := func(n *currentLegacySequenceName) *currentLegacySequenceName {
		if n == nil {
			return nil
		}
		v := *n
		v.bytes = slices.Clone(n.bytes)
		return &v
	}
	out.loadName = cloneName(source.loadName)
	if source.post != nil {
		frame := *source.post
		frame.names = make([]*currentLegacySequenceName, len(source.post.names))
		for j, n := range source.post.names {
			frame.names[j] = cloneName(n)
		}
		frame.heads = make([]currentSourceRootSlot, len(source.post.heads))
		for j, v := range source.post.heads {
			frame.heads[j] = m.sourceSlot(v)
		}
		frame.localHead = m.sourceSlot(source.post.localHead)
		frame.descriptor = m.sequenceDescriptor(source.post.descriptor)
		if source.post.growth != nil {
			g := *source.post.growth
			g.blocks = make([]currentSequenceBlock, len(g.blocks))
			g.descriptors = make([]currentSequenceDescriptor, len(g.descriptors))
			for j, v := range source.post.growth.blocks {
				g.blocks[j] = m.sequenceBlock(v)
			}
			for j, v := range source.post.growth.descriptors {
				g.descriptors[j] = m.sequenceDescriptor(v)
			}
			frame.growth = &g
		}
		out.post = &frame
	}
	return &out
}
