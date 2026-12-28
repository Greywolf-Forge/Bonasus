// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (p *particleMeshPool) popCurrentMeshPool() (nap.CurrentAVReference, error) {
	if p == nil {
		return nap.CurrentAVReference{}, errors.New("mesh pool has no backing array")
	}
	if p.nodes.size == 0 {
		return nap.CurrentAVReference{}, nil
	}
	allocation := p.nodes.slots
	p.nodes.size--
	index := p.nodes.size
	if int(index) >= len(allocation) {
		return nap.CurrentAVReference{}, errors.New("last mesh pool slot is unavailable")
	}
	temporary := allocation[index]
	if !temporary.IsNull() {
		if err := temporary.Retain(); err != nil {
			return nap.CurrentAVReference{}, err
		}
	}

	index = p.nodes.size
	allocation = p.nodes.slots
	if int(index) >= len(allocation) {
		return nap.CurrentAVReference{}, errors.New("reloaded mesh pool slot is unavailable")
	}
	previous := allocation[index]
	if !previous.IsNull() {
		if err := previous.Release(); err != nil {
			return nap.CurrentAVReference{}, err
		}
		allocation[index] = nap.CurrentAVReference{}
	}
	if !temporary.IsNull() {
		p.nodes.count--
	}
	output := temporary
	if !output.IsNull() {
		if err := output.Retain(); err != nil {
			return output, err
		}
		if err := temporary.Release(); err != nil {
			return output, err
		}
	}
	return output, nil
}
