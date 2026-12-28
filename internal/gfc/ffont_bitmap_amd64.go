package gfc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

const (
	ffontMagenta = uint32(0x00ff00ff)
	ffontCyan    = uint32(0x00ffff00)
)

type ffontBitmapPlane struct {
	pixels                  []byte
	width, height, rowPitch uint32
	offset                  uint32
	physical                *nap.CurrentPixelData
	physicalFaceBytes       uint64
}

func (p ffontBitmapPlane) validate() error {
	if p.width == 0 || p.height == 0 {
		return errors.New("FFont has an empty first mip")
	}
	row := uint64(p.width) * 4
	size := row * uint64(p.height)
	end := uint64(p.offset) + size
	storage := uint64(len(p.pixels))
	if p.physical != nil {
		if len(p.pixels) != 0 {
			return errors.New("FFont plane cannot mirror its physical PixelData")
		}
		storage = p.physicalFaceBytes
	}

	if row > math.MaxUint32 || uint64(p.rowPitch) != row ||
		size > math.MaxUint32 || end > math.MaxUint32 || end > storage {
		return errors.New("FFont RGBA32 first mip exceeds its source storage domain")
	}
	return nil
}

func (p ffontBitmapPlane) pixel(x, y uint32) uint32 {
	at := uint64(p.offset) + uint64(y)*uint64(p.rowPitch) + uint64(x)*4
	return binary.LittleEndian.Uint32(p.pixels[at : at+4])
}

func (p ffontBitmapPlane) nextRow(start uint32) (uint32, bool, error) {
	separator := func(y uint32) (bool, error) {
		for x := uint32(0); x < p.width; x++ {
			value, err := p.readPixel(x, y)
			if err != nil {
				return false, err
			}
			if value != ffontMagenta {
				return false, nil
			}
		}
		return true, nil
	}
	for y := start; y < p.height; y++ {
		whole, err := separator(y)
		if err != nil {
			return 0, false, err
		}
		if whole {
			next := y + 1
			if next >= p.height {
				return next, false, nil
			}
			second, err := separator(next)
			return next, !second, err
		}
	}
	return math.MaxUint32, false, nil
}

func (p ffontBitmapPlane) column(x, y, fixedHeight uint32, subtract *uint32) (separator bool, vertical uint32, err error) {
	end := uint64(y) + uint64(fixedHeight)
	if x >= p.width {
		return false, 0, errors.New("FFont column leaves the admitted first mip")
	}
	for row := y; uint64(row) < end; row++ {

		if row >= p.height {
			return false, vertical, errors.New("FFont row leaves the admitted first mip")
		}
		value, err := p.readPixel(x, row)
		if err != nil {
			return false, vertical, err
		}
		green := (value >> 8) & 0xff
		advance := value&0x00ff00ff == 0x00ff00ff && green > 0 && green < 0x80
		if advance {
			*subtract = green
		}
		if value == ffontCyan {
			vertical = y - row - 2 + fixedHeight
		} else if !advance && value != ffontMagenta {
			return false, vertical, nil
		}
	}
	return true, vertical, nil
}

func ffontUnsignedLoadPC24(value uint32) float64 {
	if value&0x80000000 != 0 {
		return float64(float32(value))
	}
	return float64(value)
}

func ffontAtlasCoordinate(value uint32, inverse float32) float32 {
	return float32(pc24.MulWide(ffontUnsignedLoadPC24(value), float64(inverse)))
}

func scanFFontBitmap(p ffontBitmapPlane, characters []uint16) (*ffontMetrics, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	m, err := allocateFFontMetrics(characters)
	if err != nil {
		return nil, err
	}
	return fillFFontBitmap(p, denseFFontMetricCharacters(characters), m)
}

func allocateFFontMetrics(characters []uint16) (*ffontMetrics, error) {
	span := denseFFontMetricCharacters(characters)
	m, err := allocateFFontMetricRecords(span.count)
	if err != nil {
		return m, err
	}
	return m, populateFFontMetricIndex(m, span)
}

func allocateFFontMetricRecords(count uint32) (*ffontMetrics, error) {
	if uint64(count)+1 > math.MaxUint32/24 {
		return nil, errors.New("FFont raw metric allocation wraps its source size")
	}
	return &ffontMetrics{raw: make([]ffontGlyphMetric, int(count)+1)}, nil
}

func populateFFontMetricIndex(m *ffontMetrics, characters ffontMetricCharacters) error {
	m.index = make(map[uint16]int)
	for i := uint32(0); i < characters.count; i++ {
		unit, err := characters.read(i)
		if err != nil {
			return fmt.Errorf("FFont metric map WCHAR %d: %w", i, err)
		}
		m.index[unit] = int(i)
	}
	m.index[' '] = int(characters.count)
	return nil
}

func fillFFontBitmap(p ffontBitmapPlane, characters ffontMetricCharacters, m *ffontMetrics) (*ffontMetrics, error) {
	m.imageHeight, m.imageHeightKnown = p.height, true
	m.imageWidth, m.imageWidthKnown = p.width, true
	fixedHeight, ok, err := p.nextRow(0)
	if err != nil {
		return m, err
	}
	if !ok {
		return m, errors.New("FFont has no admitted initial separator row")
	}
	m.lineHeight, m.quadHeight = float32(fixedHeight), float32(fixedHeight)
	m.lineHeightKnown, m.quadHeightKnown = true, true
	inverseWidth := pc24.DivUint32(1, p.width)
	inverseHeight := pc24.DivUint32(1, p.height)
	var x, y uint32
	for i := uint32(0); i < characters.count; i++ {
		unit, err := characters.read(i)
		if err != nil {
			return m, fmt.Errorf("FFont bitmap WCHAR %d: %w", i, err)
		}

		glyph, found := m.lookup(unit)
		if !found {
			return m, fmt.Errorf("FFont U+%04X has no mapped metric before source NULL+8 store", unit)
		}
		glyph.width, glyph.uvWidth = 0, 0
		glyph.known |= ffontMetricWidth | ffontMetricUVWidth
		glyph.u = ffontAtlasCoordinate(x, inverseWidth)
		glyph.known |= ffontMetricU
		glyph.v = ffontAtlasCoordinate(y, inverseHeight)
		glyph.known |= ffontMetricV
		var subtract, vertical uint32
		for {
			separator, offset, err := p.column(x, y, fixedHeight, &subtract)
			if err != nil {
				return m, fmt.Errorf("FFont U+%04X: %w", unit, err)
			}
			if separator {
				vertical = offset
				break
			}
			glyph.width = float32(ffontAdd(float64(glyph.width), 1))
			x++
			glyph.uvWidth = float32(ffontAdd(float64(inverseWidth), float64(glyph.uvWidth)))
		}
		glyph.vertical = float32(vertical)
		glyph.known |= ffontMetricVertical
		glyph.subtract = float32(subtract)
		glyph.known |= ffontMetricSubtract
		x++
		if x < p.width {
			separator, _, err := p.column(x, y, fixedHeight, &subtract)
			if err != nil {
				return m, err
			}
			if !separator {
				continue
			}
		}
		x = 0
		next, found, err := p.nextRow(y)
		if err != nil {
			return m, err
		}
		if !found || next-y == 1 {
			break
		}

		y = next
	}

	if m.raw[0].known&ffontMetricWidth == 0 {
		return m, errors.New("FFont space width reads unwritten raw record zero")
	}
	value := ffontAdd(pc24.X87Mul(float64(m.raw[0].width), 0.5), 1)
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= float64(math.MinInt32)-1 || value >= float64(math.MaxInt32)+1 {
		return m, errors.New("FFont space width exceeds the admitted truncating FIST32 range")
	}
	space, _ := m.lookup(' ')
	space.width = float32(uint32(int32(value)))
	space.u, space.subtract = 0, 0
	space.known |= ffontMetricWidth | ffontMetricU | ffontMetricSubtract

	for row := uint32(0); row < p.height; row++ {
		for column := uint32(0); column < p.width; column++ {
			value, err := p.readPixel(column, row)
			if err != nil {
				return m, fmt.Errorf("FFont whitening read: %w", err)
			}
			if value == ffontMagenta || value == ffontCyan {
				if err := p.writePixel(column, row, 0x00ffffff); err != nil {
					return m, fmt.Errorf("FFont whitening store: %w", err)
				}
			}
		}
	}
	return m, nil
}

func (p ffontBitmapPlane) readPixel(x, y uint32) (uint32, error) {
	if p.physical == nil {
		return p.pixel(x, y), nil
	}
	at := uint64(p.offset) + uint64(y)*uint64(p.rowPitch) + uint64(x)*4
	var word [4]byte
	if err := p.physical.ReadPhysicalBytes(uint32(at), word[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(word[:]), nil
}

func (p ffontBitmapPlane) writePixel(x, y, value uint32) error {
	at := uint64(p.offset) + uint64(y)*uint64(p.rowPitch) + uint64(x)*4
	if p.physical == nil {
		binary.LittleEndian.PutUint32(p.pixels[at:at+4], value)
		return nil
	}
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], value)
	return p.physical.WritePixelBytes(uint32(at), word[:])
}
