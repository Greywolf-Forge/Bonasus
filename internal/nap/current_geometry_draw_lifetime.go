// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"sync/atomic"
)

var ErrCurrentGeometryOccurrenceRetired = errors.New("CURRENT Geometry draw passed its renderer retirement")

const (
	currentGeometryDrawLive uint32 = iota
	currentGeometryDrawPending
	currentGeometryDrawClosed
)

type currentGeometryDrawGate struct {
	phase atomic.Uint32
}

type CurrentGeometryDrawBorrow struct {
	gate *currentGeometryDrawGate
}

func (b CurrentGeometryDrawBorrow) Admit() error {
	if b.gate == nil {
		return errors.New("Geometry draw borrow lacks its physical constructor")
	}
	switch b.gate.phase.Load() {
	case currentGeometryDrawLive, currentGeometryDrawPending:
		return nil
	case currentGeometryDrawClosed:
		return ErrCurrentGeometryOccurrenceRetired
	default:
		return errors.New("Geometry draw borrow has an invalid admission phase")
	}
}

func (b CurrentGeometryDrawBorrow) BeginRendererRetirement() error {
	if b.gate == nil {
		return unsupportedCurrent("Geometry draw retirement lacks its physical constructor")
	}
	for {
		switch b.gate.phase.Load() {
		case currentGeometryDrawClosed:
			return nil
		case currentGeometryDrawPending:
			if b.gate.phase.CompareAndSwap(currentGeometryDrawPending, currentGeometryDrawClosed) {
				return nil
			}
		default:
			return unsupportedCurrent("Geometry draw retirement requires its reached terminal prefix")
		}
	}
}

type GeometryDrawRetirementBackend interface {
	RetireCurrentGeometryDraw(CurrentGeometryDrawBorrow) error
}

func (p *EffectIssuer) SetGeometryDrawRetirement(retire func(CurrentGeometryDrawBorrow) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.geometryDrawRetirement = retire
	p.profileMu.Unlock()
}

func borrowCurrentGeometryDraw(node *plotCurrentAV) (CurrentGeometryDrawBorrow, error) {
	if node == nil || node.effectSnapshot || node.effectLifetime == nil ||
		node.effectLifetime.terminal || node.effectLifetime.retired ||
		node.geometry == nil || node.geometry.drawGate == nil ||
		node.geometry.drawGate.phase.Load() != currentGeometryDrawLive {
		return CurrentGeometryDrawBorrow{}, unsupportedCurrent("Geometry draw capture lacks its live physical constructor")
	}
	node.geometry.drawBorrowed = true
	return CurrentGeometryDrawBorrow{gate: node.geometry.drawGate}, nil
}

func retireCurrentGeometryDraw(node *plotCurrentAV) error {
	life := node.geometry
	if !life.drawBorrowed {
		return nil
	}
	borrow := CurrentGeometryDrawBorrow{gate: life.drawGate}
	if borrow.gate == nil {
		return unsupportedCurrent("Geometry draw terminal lost its physical constructor")
	}
	phase := borrow.gate.phase.Load()
	if life.drawRetirementDone {
		if phase != currentGeometryDrawClosed {
			return errors.New("Geometry completed draw retirement lost its closed admission")
		}
		return nil
	}
	if phase != currentGeometryDrawPending && phase != currentGeometryDrawClosed {
		return unsupportedCurrent("Geometry draw terminal lacks its reached terminal prefix")
	}
	if life.issuer == nil {
		return unsupportedCurrent("Geometry draw terminal lacks its process renderer endpoint")
	}
	life.issuer.profileMu.RLock()
	retire := life.issuer.geometryDrawRetirement
	life.issuer.profileMu.RUnlock()
	if retire == nil {
		return unsupportedCurrent("Geometry draw terminal lacks its ordered renderer endpoint")
	}
	if err := retire(borrow); err != nil {
		return err
	}
	if borrow.gate.phase.Load() != currentGeometryDrawClosed {
		return unsupportedCurrent("Geometry draw renderer reply did not close admission")
	}

	life.drawMaps = nil
	life.drawProperties = drawProperties{}
	life.drawRetirementDone = true
	return nil
}
