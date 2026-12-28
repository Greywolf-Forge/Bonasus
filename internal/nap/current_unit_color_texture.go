// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type CurrentUnitColorTextureCallFrame struct {
	output                           *CurrentSourceTextureSlot
	pixels                           *CurrentPixelData
	factoryPrefix                    CurrentSourceTextureReference
	localTexture                     CurrentSourceTextureSlot
	returned, outputStored, rejected bool
}

func (c *CurrentUnitColorTextureCallFrame) FinishRelease() error {
	if c == nil {
		return nil
	}
	if !c.returned {
		if !c.rejected {
			return unsupportedCurrent("Unit color factory call has no observed return; local ownership is preserved")
		}
		if !c.output.Borrow().IsNull() {
			return errors.New("Unit color rejection output is no longer empty")
		}
		if err := c.factoryPrefix.FinishRelease(); err != nil {
			return err
		}
		return c.completeReturn(CurrentSourceTextureReference{})
	}
	if !c.outputStored {
		return unsupportedCurrent("Unit color known return has not completed its caller output; local ownership is preserved")
	}

	if c.pixels != nil {
		if err := c.pixels.Release(); err != nil {
			return err
		}
		c.pixels = nil
	}
	return c.localTexture.Clear()
}

func (c *CurrentUnitColorTextureCallFrame) completeReturn(ref CurrentSourceTextureReference) error {
	c.returned = true

	if err := c.localTexture.Set(ref); err != nil {
		return err
	}
	if err := c.output.Set(ref); err != nil {
		return err
	}
	c.outputStored = true
	return c.FinishRelease()
}

func (a *CurrentAssets) AcquireUnitColorTexture(colorType int32, rgba [4]float32, output *CurrentSourceTextureSlot) (*CurrentUnitColorTextureCallFrame, error) {
	return a.AcquireUnitColorTextureWithLane(colorType, func(lane int) (float32, error) { return rgba[lane], nil }, output)
}

func (a *CurrentAssets) AcquireUnitColorTextureWithLane(colorType int32, read func(int) (float32, error), output *CurrentSourceTextureSlot) (*CurrentUnitColorTextureCallFrame, error) {
	if output == nil || !output.Borrow().IsNull() {
		return nil, errors.New("Unit color requires a fresh empty output slot")
	}
	if colorType < 0 {
		return nil, errors.New("Unit color source requires an observed ColorTypes value")
	}
	key := fmt.Sprintf("-***- GameColor%08d", colorType)
	preferences := SourceTexturePreferences{PixelLayout: 2, AlphaFormat: 2, MipMapFormat: 0}
	ref, err := a.AcquireSourceTexture(key, nil, &preferences, 0)
	if err != nil {
		return nil, err
	}
	if !ref.IsNull() {

		frame := &CurrentUnitColorTextureCallFrame{output: output, factoryPrefix: ref}
		if err := frame.completeReturn(ref); err != nil {
			return frame, err
		}
		return nil, nil
	}

	value := NIFPixelData{
		Format: 1, BitsPerPixel: 32, BytesPerPixel: 4, Flags: 1,
		RendererHint: math.MaxUint32, Palette: -1, Faces: 1,
		BytesPerFace: 16 * 16 * 4,
		Channels: [4]NIFPixelChannel{
			{Type: 0, Convention: 0, Bits: 8, Signed: true},
			{Type: 1, Convention: 0, Bits: 8, Signed: true},
			{Type: 2, Convention: 0, Bits: 8, Signed: true},
			{Type: 3, Convention: 0, Bits: 8, Signed: true},
		},
		MipMaps: []NIFMipMap{{Width: 16, Height: 16}},
		Pixels:  make([]byte, 16*16*4),
	}
	pixels, err := NewCurrentPixelData(value)
	if err != nil {
		return nil, err
	}
	frame := &CurrentUnitColorTextureCallFrame{output: output, pixels: pixels}
	if read == nil {
		return frame, errors.New("unit tint has no color channel provider")
	}
	var pixel [4]byte
	for lane := range pixel {
		component, err := read(lane)
		if err != nil {
			return frame, fmt.Errorf("unit tint type %d channel %d: %w", colorType, lane, err)
		}
		n, fraction := math.Modf(float64(component * 255))
		if math.Abs(fraction) > .5 {
			n += math.Copysign(1, fraction)
		}
		if math.IsNaN(n) || n < math.MinInt32 || n > math.MaxInt32 {
			return frame, errors.New("Unit color exceeds SDK integer representation")
		}
		pixel[lane] = byte(int32(n))
	}

	for i := 0; i < len(pixels.value.Pixels); i += 4 {
		copy(pixels.value.Pixels[i:], pixel[:])
	}

	ref, err = a.AcquireSourceTexture(key, pixels, &preferences, 0)
	frame.factoryPrefix = ref
	if err != nil {
		frame.rejected = ref.source != nil && ref.source.retired && ref.source.references == 0
		return frame, err
	}
	if err := frame.completeReturn(ref); err != nil {
		return frame, err
	}
	return nil, nil
}
