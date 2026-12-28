// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type sdkGlobeLayerData struct {
	colours        [][4]float32
	indicatorCount uint64
	owner          interface{ retire() error }
}

type globeLayerTextureCalls struct {
	denseUpload bool
	publish     func(sdkGlobeLayerData) error
	data        func() (sdkGlobeLayerData, error)
	numPlots    func() (int32, error)
	dimension   func(int) (int32, error)
	plotXY      func(uint32) (int32, int32, error)
	assets      func() *nap.CurrentAssets
	globe       func() (*nap.CurrentGlobe, error)
}

type globeLayerTextureCall struct {
	stage                      string
	running                    bool
	failure                    error
	data                       sdkGlobeLayerData
	buffer                     *nap.CurrentTextureBuffer
	pixels                     *nap.CurrentPixelData
	rawMap                     nap.NIFTextureDescriptorRaw
	globe                      *nap.CurrentGlobe
	mapReturned                bool
	plot, colour, row, channel uint32
}

func (m *globeLayerState) textureBoundary(operation string) error {
	if m == nil || m.textureCall == nil {
		return nil
	}
	call := m.textureCall
	if call.running {
		return &nap.UnsupportedCurrent{Operation: operation + " cannot reenter globe layer update during " + call.stage}
	}
	return errors.Join(&nap.UnsupportedCurrent{
		Operation: operation + " cannot overtake a stopped globe layer update at " + call.stage,
	}, call.failure)
}

func (m *globeLayerState) enterSDKTexture(c globeLayerTextureCalls) (err error) {
	if m == nil {
		return errors.New("cannot update globe textures before the layer manager is initialized")
	}
	if err = m.textureBoundary("start globe layer update"); err != nil {
		return err
	}
	call := &globeLayerTextureCall{stage: "SDK getGlobeLayerColors", running: true}
	m.textureCall = call
	defer func() {
		call.running = false
		call.failure = err
		if err == nil {
			m.textureCall = nil
		}
	}()
	return call.run(c)
}

func (call *globeLayerTextureCall) run(c globeLayerTextureCalls) error {
	var err error
	call.data, err = c.data()
	if err != nil {
		return err
	}
	call.stage = "indicator constructor"
	if c.publish != nil {
		if err := c.publish(call.data); err != nil {
			return err
		}
	} else if call.data.indicatorCount != 0 {
		return &nap.UnsupportedCurrent{
			Operation: "first globe indicator is not registered",
		}
	}

	if len(call.data.colours) == 0 {
		return call.retireSDKResult()
	}
	if uint64(len(call.data.colours)) > math.MaxUint32 {
		return &nap.UnsupportedCurrent{Operation: "globe color count exceeds 32 bits"}
	}
	call.stage = "SDK numPlots"
	plotsSigned, err := c.numPlots()
	if err != nil {
		return err
	}
	plots := uint32(plotsSigned)
	call.stage = "divide globe colors"
	if plots == 0 {
		return &nap.UnsupportedCurrent{Operation: "globe color divisor is zero"}
	}
	m := uint32(len(call.data.colours)) / plots
	call.stage = "SDK width"
	gridWidth, err := c.dimension(0)
	if err != nil {
		return err
	}
	call.stage = "SDK height"
	gridHeight, err := c.dimension(1)
	if err != nil {
		return err
	}
	width, height := uint32(gridWidth)*m, uint32(gridHeight)*m
	call.stage = "Buffer InitSize"
	call.buffer, err = nap.NewCurrentTextureBuffer(width, height)
	if err != nil {
		return err
	}
	var powWidth uint32
	for plot := uint32(0); plot < plots; plot++ {
		call.plot, call.stage = plot, "SDK plotByIndex/getX/getY"
		x, y, err := c.plotXY(plot)
		if err != nil {
			return err
		}
		x0 := uint32(x) * m
		y0 := height - (uint32(y)+1)*m
		for i := uint32(0); i < m; i++ {
			call.colour = i
			colour := call.data.colours[plot*m+i]
			for j := uint32(0); j < m; j++ {
				call.row, call.stage = j, "Buffer Pixel borrow"
				if call.pixels == nil {
					_, _, powWidth, _, err = call.buffer.Dimensions()
					if err != nil {
						return err
					}
					call.pixels, err = call.buffer.PixelData()
					if err != nil {
						return err
					}
				}
				px, py := x0+(i+j)%m, y0+j
				offset := uint32(4) * (py*powWidth + px)
				for channel := uint32(0); channel < 4; channel++ {
					call.channel, call.stage = channel, "RGBA byte store"
					value := [1]byte{globeColourByte(colour[channel])}
					if err := call.pixels.WritePixelBytes(offset+channel, value[:]); err != nil {
						return err
					}
				}
			}
		}
	}

	if c.denseUpload {
		call.stage = "initialize upload fringe"
		if err := clearGlobePadding(call.buffer); err != nil {
			return err
		}
	}
	call.stage = "Buffer NewMap"
	call.rawMap, err = call.buffer.NewMap(c.assets(), 0, 3, 0)
	if err != nil {
		return err
	}
	call.mapReturned = true
	call.stage = "fresh Engine Globe pointer"
	call.globe, err = c.globe()
	if err != nil {
		return err
	}
	if call.globe == nil {
		return &nap.UnsupportedCurrent{Operation: "globe texture update has no active globe"}
	}
	call.stage = "Globe ApplyLayerMap"
	if err := call.globe.ApplyLayerMap(&call.rawMap); err != nil {

		return err
	}
	call.stage = "Buffer retirement"
	if err := call.buffer.Retire(); err != nil {
		return err
	}
	return call.retireSDKResult()
}

func (call *globeLayerTextureCall) retireSDKResult() error {
	call.stage = "SDK result retirement"
	if call.data.owner != nil {
		if err := call.data.owner.retire(); err != nil {
			return err
		}
	}
	call.stage = "returned"
	return nil
}

func globeColourByte(v float32) byte {
	scaled := pc24.X87Mul(float64(v), 255)
	if math.IsNaN(scaled) || math.IsInf(scaled, 0) || scaled < -0x1p63 || scaled >= 0x1p63 {
		return 0
	}
	return byte(int64(scaled))
}

func clearGlobePadding(b *nap.CurrentTextureBuffer) error {
	width, height, stride, rows, err := b.Dimensions()
	if err != nil || (width == stride && height == rows) {
		return err
	}
	if width > stride || height > rows || uint64(stride)*uint64(rows) > math.MaxUint32/4 {
		return errors.New("invalid globe upload extent")
	}
	pixels, err := b.PixelData()
	if err != nil {
		return err
	}
	clearRow := make([]byte, 4*stride)
	for y := uint32(0); y < rows; y++ {
		x := uint32(0)
		if y < height {
			x = width
		}
		if x == stride {
			continue
		}
		if err := pixels.WritePixelBytes(4*(y*stride+x), clearRow[4*x:]); err != nil {
			return err
		}
	}
	return nil
}
