// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type sceneAlphaAccumulator struct {
	reference               nap.CurrentAlphaAccumulatorReference
	word34                  uint32
	word34Known             bool
	buffer38, next3C, end40 any
	constructed             bool
	closeCall               *sceneAlphaAccumulatorCloseCall
}

type sceneAlphaAccumulatorCloseCall struct {
	phase   uint8
	buffer  any
	stopped error
	running bool
}

func newSceneAlphaAccumulator(issuer *nap.EffectIssuer) (*sceneAlphaAccumulator, error) {
	a := &sceneAlphaAccumulator{}
	if issuer == nil {
		return a, errors.New("scene alpha constructor has no existing process owner")
	}
	var err error
	a.reference, err = issuer.NewCurrentAlphaAccumulator()
	if err != nil {
		return a, err
	}

	a.buffer38 = nil
	a.next3C = nil
	a.end40 = nil
	if err := a.reference.BindDerivedTerminal(a); err != nil {
		return a, err
	}
	a.constructed = true
	return a, nil
}

func (a *sceneAlphaAccumulator) FinishAlphaAccumulatorRelease(ref nap.CurrentAlphaAccumulatorReference) error {
	if a == nil || !a.constructed || ref.IsNull() || ref != a.reference {
		return errors.New("scene alpha terminal received a different physical accumulator")
	}
	if a.closeCall == nil {
		a.closeCall = &sceneAlphaAccumulatorCloseCall{buffer: a.buffer38}
	}
	c := a.closeCall
	if c.running {
		return errors.New("scene alpha terminal reentered its retained prefix")
	}
	if c.stopped != nil {
		return c.stopped
	}
	c.running = true
	defer func() { c.running = false }()
	for {
		switch c.phase {
		case 0:
			if c.buffer != nil {
				c.stopped = errors.New("scene alpha terminal reached unbound physical +38 storage free")
				return c.stopped
			}

			a.buffer38 = nil
			a.next3C = nil
			a.end40 = nil
			c.phase = 1
		case 1:

			if err := ref.FinishBaseTerminal(); err != nil {
				return err
			}
			c.phase = 2
		case 2:
			return nil
		}
	}
}
