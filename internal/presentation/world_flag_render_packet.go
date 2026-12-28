// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"slices"
)

type WorldFlagRenderPacket struct {
	header *WorldFlagCurrent
	camera WorldFrame
	currentRenderRows
}

func (p *WorldFlagRenderPacket) Header() (WorldFlagCurrent, error) {
	if err := p.validateHeader(); err != nil {
		return WorldFlagCurrent{}, err
	}
	header := *p.header
	header.CoinLayers = slices.Clone(header.CoinLayers)
	return header, nil
}

func (p *WorldFlagRenderPacket) Camera() WorldFrame { return p.camera }

func (p *WorldFlagRenderPacket) validateHeader() error {
	if p == nil || p.header == nil {
		return errors.New("WorldFlag packet DRAW lacks its validated metadata header")
	}
	if p.header.Tree != nil {
		return errors.New("WorldFlag packet DRAW retained a CURRENT tree")
	}
	if p.header.Outer < 0 {
		return errors.New("WorldFlag packet DRAW lacks its actual outer root")
	}
	return nil
}
