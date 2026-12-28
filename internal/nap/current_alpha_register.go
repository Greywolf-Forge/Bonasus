// SPDX-License-Identifier: MIT
package nap

func (p *CurrentCullPass) BorrowOccurrence(index int) (CurrentAVReference, CurrentCullProjection, error) {
	projection, err := p.Projection()
	if err != nil {
		return CurrentAVReference{}, CurrentCullProjection{}, err
	}
	if index < 0 || index >= len(p.rows) {
		return CurrentAVReference{}, CurrentCullProjection{}, unsupportedCurrent("cull occurrence is outside its current output array")
	}
	span, err := projection.Slice(index, index+1)
	if err != nil {
		return CurrentAVReference{}, CurrentCullProjection{}, err
	}
	return CurrentAVReference{node: p.rows[index].node}, span, nil
}

type currentAlphaRegister struct {
	accumulator  *currentAlphaAccumulator
	pass         *CurrentCullPass
	renderer     CurrentAccumulatorRenderer
	count, index uint32
	phase        uint8
	geometry     CurrentAccumulatorGeometry
	state        CurrentPropertyStateReference
	alpha        CurrentPropertyReference
	node         *currentAlphaListNode
	pendingDraw  error
}

func (r CurrentAlphaAccumulatorReference) Register(pass *CurrentCullPass, renderer CurrentAccumulatorRenderer) error {
	a, err := r.live()
	if err != nil {
		return err
	}
	if !renderer.known {
		return unsupportedCurrent("Alpha Register lacks its captured renderer")
	}
	if _, err := pass.Projection(); err != nil {
		return err
	}
	if uint64(len(pass.rows)) > uint64(^uint32(0)) {
		return unsupportedCurrent("Alpha input count does not fit its actual DWORD")
	}
	f := &currentAlphaRegister{accumulator: a, pass: pass, renderer: renderer, count: uint32(len(pass.rows))}
	return f.run()
}
func (f *currentAlphaRegister) run() error {
	a := f.accumulator
	for {
		switch f.phase {
		case 0:
			if f.index == f.count {
				return nil
			}
			ref, span, err := f.pass.BorrowOccurrence(int(f.index))
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			f.geometry = CurrentAccumulatorGeometry{reference: ref, span: span}
			f.phase = 1
		case 1:
			state, err := f.geometry.reference.PhysicalGeometryPropertyState()
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			f.state = state
			f.phase = 2
		case 2:
			if err := f.state.Retain(); err != nil {
				return currentAlphaStopped(f, err)
			}
			f.phase = 3
		case 3:
			if err := f.state.Release(); err != nil {
				return currentAlphaStopped(f, err)
			}
			f.phase = 4
		case 4:

			state := f.state.state
			if state == nil || state.terminal || state.retired {
				return currentAlphaStopped(f, unsupportedCurrent("Alpha Register reached unreadable captured PropertyState+08"))
			}
			f.alpha = CurrentPropertyReference{ref: state.slots[0].ref}
			f.phase = 10
		case 10:
			p, err := f.alpha.receiver()
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			if p.kind != "NiAlphaProperty" {
				return currentAlphaStopped(f, unsupportedCurrent("Alpha Register slot0 is not actual NiAlphaProperty"))
			}
			flags, known, err := f.alpha.PropertyFlags()
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			if known&1 == 0 {
				return currentAlphaStopped(f, unsupportedCurrent("Alpha blend bit is unknown"))
			}
			if flags&1 == 0 {
				f.phase = 8
			} else {
				f.phase = 11
			}
		case 11:
			if _, err := (CurrentAlphaAccumulatorReference{value: a}).live(); err != nil {
				return currentAlphaStopped(f, err)
			}
			if a.honorNoSort != 0 {
				f.phase = 12
			} else {
				f.phase = 13
			}
		case 12:
			flags, known, err := f.alpha.PropertyFlags()
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			if known&0x2000 == 0 {
				return currentAlphaStopped(f, unsupportedCurrent("Alpha no-sort bit is unknown"))
			}
			if flags&0x2000 != 0 {
				f.phase = 8
			} else {
				f.phase = 13
			}
		case 13:
			n, err := currentExplicitStateGeometry(f.geometry.reference)
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			if n.flags&0x40 != 0 {
				f.phase = 8
			} else {
				f.phase = 5
			}
		case 5:
			if _, err := (CurrentAlphaAccumulatorReference{value: a}).live(); err != nil {
				return currentAlphaStopped(f, err)
			}
			node, err := a.process.alphaListPool.take()
			if err != nil {
				return currentAlphaStopped(f, err)
			}
			f.node = node
			f.phase = 6
		case 6:
			if _, err := (CurrentAlphaAccumulatorReference{value: a}).live(); err != nil {
				return currentAlphaStopped(f, err)
			}
			node := f.node
			node.geometry = f.geometry
			node.next = nil
			node.prev = a.tail
			if tail := a.tail; tail != nil {
				tail.next = node
				a.count++
				a.tail = node
			} else {
				a.count++
				a.head = node
				a.tail = node
			}
			f.phase = 9
		case 8:
			if err := currentAlphaDraw(f.renderer, f.geometry, &f.pendingDraw); err != nil {
				return currentAlphaStopped(f, err)
			}
			f.phase = 9
		case 9:
			f.index++
			f.phase = 0
		}
	}
}
