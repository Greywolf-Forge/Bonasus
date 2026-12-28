package terrain

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
)

type HeightPlot struct {
	Kind, DirectionWE, DirectionNS int
	Water, NorthRiver, WestRiver   bool
}
type HeightMap struct {
	WaterZScale                            *float32
	Sunlight                               string
	Width, Height                          int
	WrapX, WrapY                           bool
	PlotSize, ZScale, HillScale, PeakScale float32
	WaterHeight                            int
	SampleStep                             int
	Plots                                  []HeightPlot
	Rivers                                 []RiverModel
}
type Relief struct {
	recipe                            *heightRecipe
	coastCounts                       [4]int
	sunlight                          string
	width, height, stride, rows, step int
	size, rootX, rootY, zScale, water float32
	pixels                            []byte
	digest                            [sha256.Size]byte
}

func (h *Relief) SHA256() [32]byte       { return h.digest }
func (h *Relief) Dimensions() (int, int) { return h.stride, h.rows }
func (m *HeightMap) plot(x, y int) *HeightPlot {
	if m.WrapX {
		x = (x%m.Width + m.Width) % m.Width
	}
	if m.WrapY {
		y = (y%m.Height + m.Height) % m.Height
	}
	if x < 0 || y < 0 || x >= m.Width || y >= m.Height {
		return nil
	}
	return &m.Plots[y*m.Width+x]
}
func (p *heightPatch) sample(x, y, q int) byte {
	switch q {
	case 0:
		return p[y*16+x]
	case 1:
		return p[(15-x)*16+y]
	case 2:
		return p[(15-y)*16+15-x]
	default:
		return p[x*16+15-y]
	}
}
func finite(x float32) bool { return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) }
func (m *HeightMap) qualify() error {
	if m.Width < 1 || m.Height < 1 || m.Width > (math.MaxInt-17)/16 || m.Height > (math.MaxInt-17)/16 || m.Width > math.MaxInt/m.Height || len(m.Plots) != m.Width*m.Height {
		return errors.New("invalid landscape dimensions")
	}
	if m.SampleStep != 1 && m.SampleStep != 2 || !finite(m.PlotSize) || m.PlotSize <= 0 || !finite(m.ZScale) || m.ZScale <= 0 || !finite(m.HillScale) || m.HillScale < 0 || !finite(m.PeakScale) || m.PeakScale < 0 {
		return errors.New("invalid landscape scale or sampling profile")
	}
	for i, p := range m.Plots {
		if p.Kind < 0 || p.Kind > 3 || p.NorthRiver && (p.DirectionWE < -1 || p.DirectionWE > 3) || p.WestRiver && (p.DirectionNS < -1 || p.DirectionNS > 3) {
			return fmt.Errorf("invalid SDK height source at plot %d", i)
		}
	}
	return nil
}

func BuildRelief(m HeightMap, src *HeightSources) (*Relief, error) {
	if err := m.qualify(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, errors.New("missing landscape art")
	}
	stride, rows := (m.Width+1)*16+1, (m.Height+1)*16+1
	if stride > math.MaxInt/rows {
		return nil, errors.New("landscape raster size overflow")
	}
	t, err := riverModels(m.Rivers)
	if err != nil {
		return nil, err
	}
	waterScale := m.ZScale
	if m.WaterZScale != nil {
		waterScale = *m.WaterZScale
	}
	water := float32(float64(float32(m.WaterHeight))*float64(waterScale) + .5)
	if !finite(water) {
		return nil, errors.New("nonfinite active landscape water plane")
	}
	out := &Relief{
		recipe:      &heightRecipe{sources: src, rivers: t, hill: m.HillScale, peak: m.PeakScale, wrapX: m.WrapX, wrapY: m.WrapY},
		sunlight:    m.Sunlight,
		coastCounts: [4]int{len(src.families[coast1]), len(src.families[coast3]), len(src.families[coast5]), len(src.families[coast7])},
		width:       m.Width, height: m.Height, stride: stride, rows: rows,
		size: m.PlotSize, step: m.SampleStep, zScale: m.ZScale,
		water:  water,
		rootX:  float32(-float64(m.Width+1) * float64(m.PlotSize) * .5),
		rootY:  float32(float64(m.Height+1) * float64(m.PlotSize) * .5),
		pixels: make([]byte, rows*stride),
	}
	columns, nRows := m.Width+1, m.Height+1
	if m.WrapX {
		columns--
	}
	if m.WrapY {
		nRows--
	}
	for row := range nRows {
		for column := range columns {
			if err := m.writePatch(out, column, row); err != nil {
				return nil, fmt.Errorf("relief patch %d,%d: %w", column, row, err)
			}
		}
	}
	if m.WrapX {
		period := m.Width * 16
		for y := range nRows * 16 {
			line := out.pixels[y*stride : (y+1)*stride]
			for x := period; x < stride; x++ {
				line[x] = line[x%period]
			}
		}
	}
	if m.WrapY {
		period := m.Height * 16
		for y := period; y < rows; y++ {
			copy(out.pixels[y*stride:(y+1)*stride], out.pixels[(y%period)*stride:(y%period+1)*stride])
		}
	}
	out.digest = sha256.Sum256(out.pixels)
	return out, nil
}

var coastShape = [16]struct{ family, quarterTurn int }{
	{ocean, 0}, {coast1, 0}, {coast1, 1}, {coast3, 0},
	{coast1, 2}, {coast5, 0}, {coast3, 1}, {coast7, 0},
	{coast1, 3}, {coast3, 3}, {coast5, 1}, {coast7, 3},
	{coast3, 2}, {coast7, 2}, {coast7, 1}, {flat, 0},
}

type heightOverlay struct {
	source *heightPatch
	scale  float32
}

func (m *HeightMap) writePatch(out *Relief, x, row int) error {
	y := m.Height - row
	corners := [4]*HeightPlot{m.plot(x-1, y), m.plot(x, y), m.plot(x, y-1), m.plot(x-1, y-1)}
	var piece *RiverChoice
	if corners[0] != nil {
		for _, p := range corners {
			if p != nil && (p.Kind == 0 || p.Kind == 1) {
				var err error
				piece, err = out.recipe.riverChoice((x-1+m.Width)%m.Width, y%m.Height, corners)
				if err != nil {
					return err
				}
				break
			}
		}
	}
	var patch heightPatch
	if err := out.recipe.compose(&patch, corners, piece, x, row); err != nil {
		return err
	}
	out.writeRawPatch(x, row, &patch)
	return nil
}
func (r *heightRecipe) compose(dst *heightPatch, corners [4]*HeightPlot, piece *RiverChoice, seedX, seedY int) error {
	src := r.sources
	water, hills, peaks := 0, 0, 0
	for bit, plot := range corners {
		if plot == nil || plot.Water {
			water |= 1 << bit
		}
		if plot == nil {
			continue
		}
		switch plot.Kind {
		case 0:
			peaks |= 1 << bit
		case 1:
			hills |= 1 << bit
		}
	}
	topology := coastShape[(^water)&15]
	family := src.families[topology.family]
	if len(family) == 0 {
		return fmt.Errorf("empty base source family %d", topology.family)
	}
	base := &family[artVariant(seedX, seedY, len(family))]
	var overlays [2]heightOverlay
	n := 0
	for _, layer := range [...]struct {
		mask, family int
		scale        float32
	}{{hills, hill, r.hill}, {peaks, peak, r.peak}} {
		if layer.mask == 0 {
			continue
		}
		if layer.mask > len(src.families[layer.family]) {
			return fmt.Errorf("missing relief overlay family %d mask %d", layer.family, layer.mask)
		}
		overlays[n] = heightOverlay{&src.families[layer.family][layer.mask-1], layer.scale}
		n++
	}
	var canyon *heightPatch
	var turn int
	if n != 0 && piece != nil {
		if piece.Texture < 0 || piece.Texture >= len(src.canyons) || piece.Rotation < 0 || piece.Rotation > 3 || piece.File == "" {
			return fmt.Errorf("invalid live RiverModel %+v", piece)
		}
		canyon, turn = &src.canyons[piece.Texture], piece.Rotation
	}

	if water == 0 {
		water = 15
	}
	for v := range 16 {
		dest := dst[16*v : 16*v+16]
		for u := range 16 {
			i := 16*v + u
			value := int(base.sample(u, v, topology.quarterTurn))
			if n > 0 {
				const inv255 = float32(1.0 / 255.0)
				coastScale := float32(src.masks[water][i]) * inv255
				riverScale := float32(1)
				if canyon != nil {
					riverScale = float32(canyon.sample(u, v, turn)) * inv255
				}
				for _, layer := range overlays[:n] {
					sample := float32(layer.source[i])

					contribution := float32(float32(float32(sample*riverScale)*coastScale) * layer.scale)
					if float64(contribution) > float64(math.MaxInt32-value) {
						return errors.New("height contribution exceeds native signed word")
					}
					value = min(255, value+int(contribution))
				}
			}
			dest[u] = byte(value)
		}
	}
	return nil
}
