// SPDX-License-Identifier: MIT

package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type emissionOp struct {
	bindingIssue             error
	record, modifier         int32
	clock                    KFController
	rate                     float32
	direct                   *currentDirectEmitterSource
	update, clockOnly, reset bool
	direction                *inlineChannel
}
type EmissionPlan struct {
	system           int32
	ops              []emissionOp
	delegated        []int32
	physicalOnly     bool
	initialParticles bool
}

func (p *EmissionPlan) WholePlanIssue() error {
	if p != nil && p.physicalOnly {
		return unsupportedCurrent("emission plan requires the actual CURRENT physical controller walk")
	}
	if p != nil && p.initialParticles {
		return initialParticleAdmissionIssue()
	}
	return nil
}

func initialParticleAdmissionIssue() error {
	return unsupportedCurrent("initial particles require the actual CURRENT System/Data modifier caller")
}

func PrepareEmission(w *NIFRecordWalk, system int32) (*EmissionPlan, error) {
	if w == nil || system < 0 || int(system) >= len(w.Records) {
		return nil, errors.New("emission system outside source")
	}
	ids, err := currentControllerChain(w.Records, int(system))
	if err != nil {
		return nil, err
	}
	p := &EmissionPlan{system: system}
	var emitters, updates int
	for _, id := range ids {
		r := w.Records[id]
		clock := currentControllerClock(&r)
		if clock == nil || clock.Target != system && !isCurrentParticleSystemControllerKind(r.Type) {
			return nil, fmt.Errorf("%s %d has no current system target", r.Type, id)
		}
		if !finite32(clock.Start) || !finite32(clock.Stop) || !finite32(clock.Phase) || !finite32(clock.Frequency) {
			return nil, fmt.Errorf("nonfinite controller %d", id)
		}
		switch r.Type {
		case "NiPSysEmitterCtlr":
			emitters++
		case "NiPSysUpdateCtlr":
			updates++
		case "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysResetOnLoopCtlr":
		default:

			p.delegated = append(p.delegated, id)
			p.physicalOnly = true
			continue
		}
		op, issue := bindDirectEmissionOp(w, system, id)
		if issue != nil {
			op.bindingIssue = issue
			p.physicalOnly = true
		}
		if clock.Target != system && isCurrentParticleSystemControllerKind(r.Type) {

			op.bindingIssue = unsupportedCurrent("particle System controller #%d requires its actual physical Target", id)
		}
		p.ops = append(p.ops, op)
	}
	if emitters == 0 {
		return nil, nil
	}
	if updates == 0 {
		return nil, fmt.Errorf("particle system %d lacks its update clock", system)
	}

	for _, link := range w.Records[system].References {
		if link.Role != "geometry-data" {
			continue
		}
		if id := link.Value; id >= 0 && int(id) < len(w.Records) {
			if data := w.Records[id].ParticleData; data != nil {
				p.initialParticles = data.Active != 0 || data.Added != 0
			}
		}
		break
	}
	return p, nil
}

func bindDirectEmissionOp(w *NIFRecordWalk, system, i int32) (emissionOp, error) {
	r := w.Records[i]
	op := emissionOp{record: i, modifier: -1, clock: *r.Clock}
	op.clock.Flags |= 0x80
	switch r.Type {
	case "NiPSysEmitterInitialRadiusCtlr":

		op.clockOnly = true
		return op, unsupportedCurrent("InitialRadius requires its actual physical Float/named owner")
	case "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr":

		op.clockOnly = true
		return op, unsupportedCurrent("%s requires its actual physical Float/named owner", r.Type)
	case "NiPSysEmitterDeclinationVarCtlr":

		m, err := namedVolumeModifier(w.Records, int(system), r.Name)
		if err != nil {
			return op, err
		}
		op.modifier = m
		op.clockOnly = true
		if k := op.clock.Interpolator; k >= 0 {
			if int(k) >= len(w.Records) || w.Records[k].FloatInterpolator == nil {
				return op, fmt.Errorf("missing current emitter direction input %d", k)
			}
			it := w.Records[k].FloatInterpolator
			ch := &inlineChannel{node: -1}
			ch.posed[0] = it.Scalar
			if i := it.Data; i >= 0 {
				if int(i) >= len(w.Records) || w.Records[i].FloatData == nil {
					return op, fmt.Errorf("missing current emitter direction track %d", i)
				}
				ch.keys = *w.Records[i].FloatData
				if len(ch.keys.Keys) > 1 && ch.keys.Mode != 1 && ch.keys.Mode != 2 {
					return op, fmt.Errorf("unsupported current emitter direction interpolation %d", ch.keys.Mode)
				}
				if err := validateTrack(ch.keys); err != nil {
					return op, err
				}
			}
			op.direction = ch
		}
	case "NiPSysResetOnLoopCtlr":

		op.clock.Flags &^= 6
		op.reset = true
	case "NiPSysUpdateCtlr":
		op.update = true
	case "NiPSysEmitterCtlr":
		if op.clock.Flags&0x20 != 0 {
			return op, fmt.Errorf("emitter %d requires managed blend inputs", i)
		}
		var err error
		op.direct, err = bindCurrentDirectEmitter(w.Records, i)
		if err != nil {
			return op, err
		}
	default:
		return op, fmt.Errorf("particle chain %d requires %s", system, r.Type)
	}
	return op, nil
}

type emissionState struct {
	physical      *currentTimeController
	clock         inlineState
	previous      float32
	active        byte
	selectedFloat currentKFInputIdentity
	selectedKnown bool

	scratch []float32
}

type EmissionActions struct {
	Birth  func(*EmissionDemand) (bool, error)
	Update func(float32, bool) error
}
type EmissionPlayback struct {
	actions                 *EmissionActions
	emitterFlag             *bool
	source                  *EmissionPlan
	inputs                  *InlinePlayback
	inputIssue              error
	physicalSnapshotPending bool
	snapshotImport          *CurrentImport
	snapshotOccurrence      int
	ops                     []emissionState
	systemTime              *float32
	resetPending            bool
	first                   *EmissionDemand
	issue                   error
	directions              map[int32]float32
}
type EmissionDemand struct {
	System, Controller, Modifier int32
	CallerTime, SystemTime, Rate float32
	Offsets                      []float32
	DeclinationVariation         *float32 `json:",omitempty"`
}

func (p *EmissionPlan) Instance(inputs *InlinePlayback) *EmissionPlayback {
	current := float32(-math.MaxFloat32)
	b, err := p.InstanceWithSystemTime(&current, inputs)
	if err != nil {
		return &EmissionPlayback{source: p, systemTime: &current, issue: err}
	}
	return b
}

func (p *EmissionPlan) InstanceWithSystemTime(current *float32, inputs *InlinePlayback) (*EmissionPlayback, error) {
	if p == nil || current == nil {
		return nil, errors.New("emission requires its existing physical System time")
	}
	b := p.instanceWithSystemTime(current)

	if inputs != nil {
		if err := b.BindCurrentInputs(inputs); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func (p *EmissionPlan) instanceWithSystemTime(current *float32) *EmissionPlayback {
	b := &EmissionPlayback{source: p, systemTime: current, ops: make([]emissionState, len(p.ops))}
	for i, c := range p.ops {
		b.ops[i] = emissionState{previous: -math.MaxFloat32, clock: newInlineState(c.clock)}
	}
	return b
}

func (b *EmissionPlayback) CloneStateWithSystemTime(current *float32, inputs *InlinePlayback) (*EmissionPlayback, error) {
	if b == nil {
		return nil, nil
	}
	if b.systemTime == nil || current == nil || current == b.systemTime {
		return nil, errors.New("emission snapshot requires a distinct physical System time")
	}
	out := b.cloneStateWithSystemTime(current)
	if err := out.rebaseCurrentEmitterInputs(b.inputs, inputs, b); err != nil {
		return nil, err
	}
	*current = *b.systemTime
	return out, nil
}

func (b *EmissionPlayback) SetFirstEmitterActive(active bool) { b.emitterFlag = &active }
func (b *EmissionPlayback) Pending() *EmissionDemand          { return b.first }
func (b *EmissionPlayback) Blocked() bool                     { return b.first != nil || b.issue != nil }

func (b *EmissionPlayback) Advance(caller float32, cache *InlineTimeCache) error {
	return b.AdvanceLive(caller, cache, nil)
}
func (b *EmissionPlayback) AdvanceLive(caller float32, cache *InlineTimeCache, actions *EmissionActions) error {
	if err := b.source.WholePlanIssue(); err != nil {
		return err
	}
	if b.first != nil || b.issue != nil {
		return b.issue
	}
	if cache == nil {
		return errors.New("missing particle controller clock cache")
	}
	b.actions = actions
	defer func() { b.actions = nil }()
	for index := range b.source.ops {
		if err := b.advanceController(index, caller, cache); err != nil {
			return err
		}
		if b.first != nil {
			return nil
		}
	}
	return nil
}

func (b *EmissionPlayback) AdvanceControllerLive(id int32, caller float32, cache *InlineTimeCache, actions *EmissionActions) (bool, error) {
	if b == nil || b.source == nil {
		return false, nil
	}
	index := -1
	for i := range b.source.ops {
		if b.source.ops[i].record == id {
			index = i
			break
		}
	}
	if index < 0 {
		return false, nil
	}
	if b.first != nil || b.issue != nil {
		return true, b.issue
	}
	if cache == nil {
		return true, errors.New("missing particle controller clock cache")
	}
	b.actions = actions
	defer func() { b.actions = nil }()
	return true, b.advanceController(index, caller, cache)
}

func (b *EmissionPlayback) ControllerAdmissionIssue(id int32) error {
	if b == nil || b.source == nil || b.first != nil || b.issue != nil || b.physicalSnapshotPending {
		return nil
	}
	for index, op := range b.source.ops {
		if op.record == id {
			return b.initialParticlesIssue(index)
		}
	}
	return nil
}

func (b *EmissionPlayback) initialParticlesIssue(index int) error {
	if b.source.initialParticles && b.ops[index].physical == nil {
		return initialParticleAdmissionIssue()
	}
	return nil
}

func (b *EmissionPlayback) advanceController(index int, caller float32, cache *InlineTimeCache) error {
	if b.physicalSnapshotPending {
		return unsupportedCurrent("emission snapshot awaits its copied physical CURRENT head")
	}
	s := &b.ops[index]
	source := b.source.ops[index]
	if err := b.initialParticlesIssue(index); err != nil {
		return err
	}

	if s.physical == nil && source.bindingIssue != nil {
		b.issue = source.bindingIssue
		return b.issue
	}
	value, err := s.currentOperation(source)
	if err != nil {
		return err
	}
	op := &value
	c := op.clock
	if s.physical != nil && isCurrentParticleSystemControllerKind(s.physical.life.kind) {
		var err error

		if b.snapshotImport != nil || s.physical.life.snapshot {
			if b.snapshotImport == nil {
				err = unsupportedCurrent("emission System snapshot lacks its exact copied head binding")
			} else {
				object, objectErr := b.snapshotImport.Object(b.snapshotOccurrence)
				if objectErr != nil {
					err = objectErr
				} else {
					err = b.snapshotImport.updatePlotParticleSystemController(s.physical, object, caller, cache)
				}
			}
		} else {
			err = s.physical.updatePhysicalParticleSystemController(caller, cache)
		}
		if err != nil {
			b.issue = err
		}
		return err
	}

	if s.physical != nil && isCurrentPhysicalEmitterFloatController(s.physical.life.kind) {
		err := b.updatePhysicalEmitterFloat(s, caller, cache)
		if err != nil {
			b.issue = err
		}
		return err
	}
	if !op.update && !op.clockOnly && !op.reset && b.emitterFlag != nil {

		first := true
		for i := 0; i < index; i++ {
			if previous := b.ops[i].physical; previous != nil {
				if previous.life.kind == "NiPSysEmitterCtlr" {
					first = false
					break
				}
				continue
			}
			previous := &b.source.ops[i]
			if !previous.update && !previous.clockOnly && !previous.reset {
				first = false
				break
			}
		}
		if first {
			if *b.emitterFlag {
				c.Flags |= 8
			} else {
				c.Flags &^= 8
			}
		}
	}
	if !op.update && !op.clockOnly && !op.reset {
		current := *op
		current.clock = c
		if err := b.updateCurrentDirectEmitter(&current, s, caller, cache); err != nil {
			b.issue = err
			return err
		}
		return nil
	}
	if op.update {
		c.Start = -math.MaxFloat32
		c.Stop = math.MaxFloat32
		c.Flags = (c.Flags &^ 2) | 4
		if s.physical != nil {
			s.physical.clock.Start, s.physical.clock.Stop, s.physical.clock.Flags = c.Start, c.Stop, c.Flags
		}
	}
	t, ok, err := s.clock.time(c, caller, cache)
	if err != nil {
		b.issue = err
		return err
	}
	if op.update && s.physical != nil {

		s.physical.clock.Stop, s.physical.clock.Start = 0, 0
	}
	if !ok {
		return nil
	}
	if op.reset {
		if s.previous != -math.MaxFloat32 && s.previous > t {
			b.resetPending = true
		}
		s.previous = t
		return nil
	}
	if op.clockOnly {
		if op.direction != nil {
			value, err := s.clock.sample(op.direction, t)
			if err != nil {
				b.issue = err
				return err
			}
			if value[0] != -math.MaxFloat32 {
				if b.directions == nil {
					b.directions = make(map[int32]float32)
				}
				b.directions[op.modifier] = value[0]
			}
		}
		return nil
	}
	if op.update {
		if b.actions != nil && b.actions.Update != nil {
			if err := b.actions.Update(t, b.resetPending); err != nil {
				b.issue = err
				return err
			}
		}
		b.resetPending = false
		*b.systemTime = t
		return nil
	}
	return nil
}

func birthWord(value float64) uint16 {
	if math.IsNaN(value) || value >= 0x1p63 || value < -0x1p63 {
		return 0
	}
	return uint16(int64(value))
}

func (b *EmissionPlayback) interval(op *emissionOp, s *emissionState, caller, systemTime, end, begin, activeBegin, activeEnd float32) error {
	if !(op.rate > 0 && activeBegin < activeEnd && end > activeBegin && begin < activeEnd) {
		return nil
	}
	endOffset := float32(currentX87Sub(float64(min(end, activeEnd)), float64(activeBegin)))
	beginOffset := float64(0)
	if begin >= activeBegin {
		beginOffset = currentX87Sub(float64(begin), float64(activeBegin))
	}
	a := birthWord(currentX87Mul(beginOffset, float64(op.rate)))
	z := birthWord(currentX87Mul(float64(endOffset), float64(op.rate)))
	count := z - a
	step := float32(pc24.X87Div(1, float64(op.rate)))
	s.scratch = s.scratch[:0]
	for j := 0; j < int(count); j++ {
		a++

		value := float32(currentX87Sub(float64(endOffset), currentX87Mul(float64(a), float64(step))))
		if len(s.scratch) == cap(s.scratch) {
			capacity := max(1, 2*cap(s.scratch))
			grown := make([]float32, len(s.scratch), capacity)
			copy(grown, s.scratch)
			s.scratch = grown
		}
		s.scratch = append(s.scratch, value)
	}
	modifier, err := s.currentModifier(op.modifier)
	if err != nil {
		return err
	}
	d := &EmissionDemand{System: b.source.system, Controller: op.record, Modifier: modifier, CallerTime: caller, SystemTime: systemTime, Rate: op.rate, Offsets: s.scratch}
	if value, ok := b.directions[op.modifier]; ok && s.physical == nil {
		d.DeclinationVariation = &value
	}
	if b.actions != nil && b.actions.Birth != nil {
		b.first = d
		accepted, err := b.actions.Birth(d)
		if err != nil {
			return err
		}
		if accepted {
			b.first = nil
		}
	} else if count != 0 {
		b.first = d
	}
	return nil
}
