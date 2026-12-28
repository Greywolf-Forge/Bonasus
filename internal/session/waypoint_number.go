//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"strconv"
	"unicode/utf16"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

func (h *services) publishWaypointNumbers(p gamecore.Provider, path *InterfacePath) error {
	for i := range path.Nodes {
		turn, _ := path.MarkerAt(i)
		if turn <= 0 || path.Numbers[turn] != nil {
			continue
		}
		if err := (applicationFontSource{h, p}).check(); err != nil {
			return err
		}
		fonts := h.font.application
		if h.done || fonts == nil || fonts.closing || fonts.closed || fonts.number == nil {
			return errors.New("waypoint has no live NumberFont")
		}
		font, err := fonts.number.BorrowResource()
		if err != nil {
			return err
		}
		if path.Atlas == nil {
			path.Atlas, err = font.ProjectedAtlas()
			if err != nil {
				return err
			}
			path.Numbers = make(map[int][]gfc.FFontQuad)
		}
		quads, err := h.waypointNumber(font, turn)
		if err != nil {
			return fmt.Errorf("waypoint %d: %w", turn, err)
		}
		path.Numbers[turn] = quads
	}
	return nil
}

func (h *services) waypointNumber(font *gfc.FFont, turn int) (quads []gfc.FFontQuad, err error) {
	tree, err := h.graphicsAssets.NewPlotTree()
	if err != nil {
		return nil, err
	}
	text := gfc.AllocateFFontText()
	if err = text.Initialize(tree, font); err != nil {
		return nil, err
	}
	root, err := text.Root()
	if err != nil {
		return nil, err
	}
	var owner nap.CurrentAVSlot
	if err = owner.Set(root); err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, text.Destroy(), owner.Clear())
	}()
	if err = text.Assign(utf16.Encode([]rune(strconv.Itoa(turn))), true); err != nil {
		return nil, err
	}
	if err = text.SetCompanionColor([4]float32{}); err != nil {
		return nil, err
	}
	return text.BillboardQuads()
}
