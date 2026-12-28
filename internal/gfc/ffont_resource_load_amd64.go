// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/nap"
)

type ffontLoadCall struct {
	filename            string
	characters          fstring.WideData
	characterCount      uint32
	characterCountKnown bool
	phase               string
	stopped             error
	returned            bool

	initialSource   nap.CurrentSourceTextureReference
	processedSource nap.CurrentSourceTextureReference
	property        nap.CurrentPropertyReference
	pixels          *nap.CurrentPixelData
	pixelsOwned     bool
	filenameCopy    *ffontFilenameCopy
}

func (c *ffontLoadCall) stop(err error) error {
	c.stopped = fmt.Errorf("FFont %s: %w", c.phase, err)
	return c.stopped
}

func ffontCString(value string) string {
	if end := strings.IndexByte(value, 0); end >= 0 {
		return value[:end]
	}
	return value
}

func ffontSourceBasename(value string) string {

	if at := strings.LastIndexByte(value, '\\'); at >= 0 {
		return value[at+1:]
	}
	if at := strings.LastIndexByte(value, '/'); at >= 0 {
		return value[at+1:]
	}
	return value
}

func (f *FFont) loadResource(filename string, characters fstring.WideData) error {
	if f == nil || f.process == nil || f.process.issuer == nil ||
		f.assets == nil || f.closing || f.closed || f.ready {
		return errors.New("FFont load has no fresh constructed resource")
	}
	if f.load != nil {

		if f.load.stopped != nil {
			return f.load.stopped
		}
		return errors.New("FFont already has an unfinished loader invocation")
	}
	call := &ffontLoadCall{
		filename:   strings.Clone(ffontCString(filename)),
		characters: characters,
	}
	f.load = call
	preferences := nap.SourceTexturePreferences{PixelLayout: 2, AlphaFormat: 3, MipMapFormat: 0}
	call.phase = "font resource: open image"
	var err error
	call.initialSource, err = f.assets.AcquireFileSourceTexture(call.filename, &preferences, 0)
	if err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: adopt source"
	if err = f.source.Set(call.initialSource); err != nil {
		return call.stop(err)
	}
	call.initialSource = nap.CurrentSourceTextureReference{}
	call.phase = "font resource: copy filename"
	call.filenameCopy = &ffontFilenameCopy{
		destination: &f.filename, input: call.filename, allocate: newFFontFilenameMemory,
	}
	if err = call.filenameCopy.Run(); err != nil {
		return call.stop(err)
	}

	call.phase = "font resource: count wide characters"
	call.characterCount, err = ffontCharacterLength(call.characters)
	if err != nil {
		return call.stop(err)
	}
	call.characterCountKnown = true
	call.phase = "font resource: publish glyph table"
	f.metrics, err = allocateFFontMetricRecords(call.characterCount)
	if err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: insert glyphs"
	if err = populateFFontMetricIndex(f.metrics, rawFFontMetricCharacters(call.characters, call.characterCount)); err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: load source pixels"
	source := f.source.Borrow()
	if source == (nap.CurrentSourceTextureReference{}) {
		return call.stop(errors.New("actual NULL SourceTexture receiver; not the missing-PixelData diagnostic"))
	}

	if _, err = source.LoadPixelData(); err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: get current pixels"
	call.pixels, err = f.source.Borrow().PixelData()
	if err != nil {
		return call.stop(err)
	}
	if call.pixels == nil {
		call.phase = "font resource: report missing font"
		return call.stop(errors.New("actual diagnostic binding is not qualified; normal return and property suffix are not assumed"))
	}
	call.phase = "font resource: retain pixel data"
	if err = call.pixels.Retain(); err != nil {
		return call.stop(err)
	}
	call.pixelsOwned = true
	call.phase = "font resource: read base mip header"

	value, err := call.pixels.Layout()
	if err != nil {
		return call.stop(err)
	}
	if len(value.MipMaps) == 0 {
		return call.stop(errors.New("physical PixelData has no first mip header"))
	}
	mip := value.MipMaps[0]

	f.metrics.imageHeight = mip.Height
	f.metrics.imageHeightKnown = true
	f.metrics.imageWidth = mip.Width
	f.metrics.imageWidthKnown = true
	call.phase = "font resource: read base mip storage"
	if value.Format != 1 || value.BitsPerPixel != 32 ||
		value.BytesPerPixel != 4 || value.Faces != 1 {
		return call.stop(errors.New("physical FFont pixel plane is outside the admitted single-face RGBA32 domain"))
	}
	plane := ffontBitmapPlane{
		physical: call.pixels, physicalFaceBytes: uint64(value.BytesPerFace),
		width: mip.Width, height: mip.Height,
		rowPitch: mip.Width * 4, offset: mip.Offset,
	}
	if err = plane.validate(); err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: scan metrics and markers"
	if _, err = fillFFontBitmap(plane, rawFFontMetricCharacters(call.characters, call.characterCount), f.metrics); err != nil {
		return call.stop(err)
	}

	if f.atlas != nil {
		if f.atlas, err = plane.projectedAtlas(); err != nil {
			return call.stop(err)
		}
	}
	call.phase = "font resource: derive processed texture key"
	basename, err := readFFontFilename(f.filename)
	if err != nil {
		return call.stop(err)
	}
	key, err := ffontProcessedSourceKey(basename)
	if err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: read texture preferences"
	preferences, err = f.source.Borrow().Preferences()
	if err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: build processed texture"
	call.processedSource, err = f.assets.AcquireSourceTexture(key, call.pixels, &preferences, 0)
	if err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: replace source"
	if err = f.source.Set(call.processedSource); err != nil {
		return call.stop(err)
	}
	call.processedSource = nap.CurrentSourceTextureReference{}
	call.phase = "font resource: finalize texture"
	source = f.source.Borrow()
	if source == (nap.CurrentSourceTextureReference{}) {
		return call.stop(errors.New("actual NULL processed SourceTexture receiver"))
	}
	if err = source.DropPixelData(); err != nil {
		return call.stop(err)
	}
	call.phase = "font resource: release pixel data"
	if err = call.pixels.Release(); err != nil {
		return call.stop(err)
	}
	call.pixelsOwned = false
	call.pixels = nil

	for index, kind := range [...]string{
		"NiTexturingProperty", "NiVertexColorProperty",
		"NiAlphaProperty", "NiAlphaProperty",
	} {
		call.phase = fmt.Sprintf("font resource: create property %d", index)
		call.property, err = f.process.issuer.NewCurrentProperty(kind)
		if err != nil {
			return call.stop(err)
		}
		call.phase = fmt.Sprintf("font resource: retain property %d", index)
		if err = f.properties[index].Set(call.property); err != nil {
			return call.stop(err)
		}
		call.property = nap.CurrentPropertyReference{}
		property := f.properties[index].Borrow()
		if index == 0 {
			call.phase = "font resource: read texturing property"
			texturing, err := property.Texturing()
			if err != nil {
				return call.stop(err)
			}
			call.phase = "font resource: set base map"
			if err = texturing.SetCurrentBaseTexture(f.source.Borrow()); err != nil {
				return call.stop(err)
			}
			call.phase = "font resource: set base filter"
			if err = texturing.SetCurrentBaseFilter(2); err != nil {
				return call.stop(err)
			}
			continue
		}
		masks := [][2]uint16{{0xffcf, 8}, {0xfff8, 0}}
		if index >= 2 {
			masks = [][2]uint16{
				{0xffff, 1}, {0xffed, 0x000c}, {0xfeff, 0x00e0},
				{0xffff, 0x0200}, {0xf7ff, 0x1400}, {0xdfff, 0},
			}
			if index == 3 {
				masks[2] = [2]uint16{0xfe1f, 0}
			}
		}
		for position, mask := range masks {
			call.phase = fmt.Sprintf("font resource: set property %d flag %d", index, position)
			if err = property.MaskFlags(mask[0], mask[1]); err != nil {
				return call.stop(err)
			}
		}
		if index >= 2 {
			call.phase = fmt.Sprintf("font resource: set property %d threshold", index)
			alpha, err := property.Alpha()
			if err != nil {
				return call.stop(err)
			}
			alpha.Threshold = 0
		}
	}
	f.spacing = 1
	call.phase = "font resource: complete"
	call.returned = true
	f.ready = true
	f.load = nil
	return nil
}

func ffontProcessedSourceKey(basename string) (string, error) {
	if len(basename) < 3 || len(basename) >= 512 {
		return "", errors.New("font basename leaves the admitted source jas scratch span")
	}
	return basename[:len(basename)-3] + "jas", nil
}
