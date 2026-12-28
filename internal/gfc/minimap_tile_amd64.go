// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type minimapTileCall struct {
	child *minimapCameraState
	layer int32
	x, y  int32
	color *nap.NIFVec4

	pixels         *nap.CurrentPixelData
	base, offset   uint32
	values         [4]byte
	alphaProduct   float64
	alphaConverted bool
	copy, channel  uint8
	writes         uint8
	phase          uint8
	result         int32
	running        bool
	returned       bool
	stopped        error
}

func newMinimapTileCall(child *minimapCameraState, layer, x, y int32, color *nap.NIFVec4) *minimapTileCall {
	return &minimapTileCall{child: child, layer: layer, x: x, y: y, color: color}
}

func (c *minimapTileCall) layout() (nap.NIFPixelData, error) {
	if c.pixels == nil {
		return nap.NIFPixelData{}, errors.New("minimap tile reached NULL PixelData")
	}
	layout, err := c.pixels.Layout()
	if err != nil {
		return nap.NIFPixelData{}, err
	}
	if len(layout.MipMaps) == 0 {
		return nap.NIFPixelData{}, errors.New("minimap tile has no actual width0/offset0")
	}
	return layout, nil
}

func (c *minimapTileCall) run() (int32, error) {
	if c == nil {
		return 0, errors.New("minimap tile has no call frame")
	}
	if c.returned {
		return c.result, nil
	}
	if c.stopped != nil {
		return 0, c.stopped
	}
	if c.running {
		return 0, errors.New("minimap tile is already executing")
	}
	c.running = true
	defer func() { c.running = false }()
	stop := func(err error) (int32, error) { c.stopped = err; return 0, err }
	reject := func() (int32, error) { c.result, c.returned = 5, true; return 5, nil }
	for {
		switch c.phase {
		case 0:
			if c.child == nil || !c.child.initialWordsKnown {
				return stop(errors.New("minimap tile has no observed physical child words"))
			}

			if c.x >= int32(c.child.axis0) {
				return reject()
			}
			c.phase = 1
		case 1:
			if c.y >= int32(c.child.axis4) {
				return reject()
			}
			c.phase = 2
		case 2:
			if uint32(c.layer) >= uint32(len(c.child.source60)) {
				return stop(errors.New("minimap tile layer pointer is outside represented physical slots"))
			}
			source := c.child.source60[c.layer].Borrow()
			if source.IsNull() {
				return reject()
			}
			var err error
			c.pixels, err = source.PixelData()
			if err != nil {
				return stop(err)
			}
			c.phase = 3
		case 3:
			layout, err := c.layout()
			if err != nil {
				return stop(err)
			}
			row := layout.MipMaps[0].Width * uint32(c.y)
			if c.color == nil {
				return stop(errors.New("minimap tile reached NULL RGBA argument"))
			}
			red := ffontMul(float64(c.color.X), 255)
			c.base = layout.MipMaps[0].Offset
			c.offset = c.base + (row+uint32(c.x))*layout.BytesPerPixel
			c.values[0] = byte(pc24.TruncateInt32(red))
			c.values[1] = byte(pc24.TruncateInt32(ffontMul(float64(c.color.Y), 255)))
			c.values[2] = byte(pc24.TruncateInt32(ffontMul(float64(c.color.Z), 255)))
			c.alphaProduct = ffontMul(float64(c.color.W), 255)
			c.phase = 4
		case 4:
			if c.copy == 0 && c.channel == 2 && !c.alphaConverted {

				c.values[3] = byte(pc24.TruncateInt32(c.alphaProduct))
				c.alphaConverted = true
			}
			offsets := [4]uint32{2, 1, 0, 3}
			value := [1]byte{c.values[c.channel]}
			if err := c.pixels.WritePixelBytes(c.offset+offsets[c.channel], value[:]); err != nil {
				return stop(err)
			}
			c.writes++
			c.channel++
			if c.channel == 4 {
				c.channel = 0
				c.copy++
				if c.copy == 4 {
					c.phase = 6
				} else {
					c.phase = 5
				}
			}
		case 5:

			y := uint32(c.y)
			if c.copy >= 2 {
				y = c.child.axis4 + y
			}
			layout, err := c.layout()
			if err != nil {
				return stop(err)
			}
			row := y * layout.MipMaps[0].Width
			if c.copy == 1 || c.copy == 3 {
				row += c.child.axis0
			}
			c.offset = c.base + (row+uint32(c.x))*layout.BytesPerPixel
			c.phase = 4
		case 6:
			if err := c.pixels.IncrementSourceRevision(); err != nil {
				return stop(err)
			}
			c.result, c.returned = 0, true
			return 0, nil
		default:
			return stop(errors.New("unknown minimap tile phase"))
		}
	}
}
