// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type ffontCompanionDimensions struct {
	width, height           float32
	zero114, zeroE4, zeroF4 uint32
	entered, returned       bool
	phase                   string
	stopped                 error
	pendingToken            *byte
}

func (d *ffontCompanionDimensions) stop(err error) error {
	d.stopped = fmt.Errorf("FFont companion %s: %w", d.phase, err)
	return d.stopped
}

func (d *ffontCompanionDimensions) initialize(process *ffontProcess, source FFontRendererSource) error {
	if d.entered {
		if d.stopped != nil {
			return d.stopped
		}
		return errors.New("FFont companion dimensions constructor was already entered")
	}
	if process == nil || process.issuer == nil {
		return errors.New("FFont companion dimensions has no actual process")
	}
	d.entered = true

	if process.companionDimensionToken == nil {
		process.companionDimensionToken = new(byte)
	}
	d.phase = "font viewport: get renderer"
	if source == nil {
		return d.stop(errors.New("current renderer source is not bound"))
	}
	renderer, err := source.CurrentFFontRenderer()
	if err != nil {
		return d.stop(err)
	}
	var width int32
	if renderer != nil {
		d.phase = "font viewport: request width buffer"
		read := false
		err = renderer.WithCurrentOnscreenColorBuffer(func(buffer nap.Current2DBufferReference) error {
			d.phase = "font viewport: read width"
			word, _, err := buffer.Dimensions()
			if err != nil {
				return err
			}
			width = int32(word)
			read = true
			return nil
		})
		if err != nil {
			return d.stop(err)
		}
		if !read {
			return d.stop(errors.New("onscreen buffer scope returned without reading width"))
		}

		d.phase = "font viewport: refresh renderer"
		renderer, err = source.CurrentFFontRenderer()
		if err != nil {
			return d.stop(err)
		}
	}
	d.zero114 = 0
	d.width = float32(width)

	if process.companionDimensionToken == nil {
		d.pendingToken = new(byte)
		d.phase = "font viewport: get renderer after allocation"
		renderer, err = source.CurrentFFontRenderer()
		if err != nil {
			return d.stop(err)
		}

		process.companionDimensionToken = d.pendingToken
		d.pendingToken = nil
	}
	var height int32
	if renderer != nil {
		d.phase = "font viewport: request height buffer"
		read := false
		err = renderer.WithCurrentOnscreenColorBuffer(func(buffer nap.Current2DBufferReference) error {
			d.phase = "font viewport: read height"
			_, word, err := buffer.Dimensions()
			if err != nil {
				return err
			}
			height = int32(word)
			read = true
			return nil
		})
		if err != nil {
			return d.stop(err)
		}
		if !read {
			return d.stop(errors.New("onscreen buffer scope returned without reading height"))
		}
	}
	d.zeroE4 = 0
	d.zeroF4 = 0
	d.height = float32(height)
	d.phase = "font viewport: complete"
	d.returned = true
	return nil
}
