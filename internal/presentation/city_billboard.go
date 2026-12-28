package presentation

import (
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"image"
	"math"
	"slices"
)

const (
	CityNameMarker = iota
	CityPopulationMarker
	CityProductionMarker
	CityIconsMarker
	CityProgressRoot
	CityPopulationShape
	CityProductionShape
	CityGlowShape
	CityBackgroundShape
	CityMarkerCount
)

func CityMarkerNames() []string {
	return []string{
		CityNameMarker: "CityTextMarker", CityPopulationMarker: "CitySizeTextMarker",
		CityProductionMarker: "ProductionTextMarker", CityIconsMarker: "IconTextMarkerTop",
		CityProgressRoot: "ProgressBars", CityPopulationShape: "CityPopulation",
		CityProductionShape: "ProductionSymbol", CityGlowShape: "billboard_glow", CityBackgroundShape: "BaseBarBackground",
	}
}

type CityMeter struct {
	Shown     bool
	Palette   [][4]float32
	Fractions []float32
}

type CityEffects struct {
	Revision          uint64
	Queried, NeedsCRT bool
	Names             []string
	Models            []EffectModel
}

func (s CityEffects) SameDemand(v CityEffects) bool {
	return s.Queried == v.Queried && s.NeedsCRT == v.NeedsCRT && slices.Equal(s.Names, v.Names)
}

type CityBillboard struct {
	FontSHA                                                             string
	AngleScale, DistanceScale                                           DetailCurve
	TextPosition                                                        [4][3]float32
	TextScale                                                           [4]float32
	ModelScale                                                          float32
	Text                                                                [4]gametext.GlyphRun
	Name, Population, Order, Icons                                      string
	Model, ModelSHA, Texture, Glow, ProductionIcon, IconMask, IconBevel string
	Scale                                                               float32
	Selected, Selectable, Capital                                       bool
	Dot, Ink, Background                                                [4]float32
	Food, Production                                                    CityMeter
}

func (m CityMeter) Geometry() ([]BarVertex, []int32) {
	width := math.Float32frombits(0x42ffdeb8) - 8
	if len(m.Palette) == 0 || len(m.Palette) != len(m.Fractions) {
		return nil, nil
	}
	color := func(i int) [4]float32 {
		if i&1 != 0 {
			return [4]float32{}
		}
		return m.Palette[i/2]
	}
	vertices, indices := segmentedBar(len(m.Palette), width, width, 14, 0, color, func(i int) float32 { return m.Fractions[i/2] })
	return flatBar(vertices, indices)
}

func flatBar(vertices []BarVertex, indices []int32) ([]BarVertex, []int32) {
	flat := make([]BarVertex, len(indices))
	order := make([]int32, len(indices))
	for i, index := range indices {
		flat[i], order[i] = vertices[index], int32(i)
		flat[i].RGBA = vertices[indices[i-i%3]].RGBA
	}
	return flat, order
}

func CityMeterPosition(food bool) [3]float32 {
	width := math.Float32frombits(0x42ffdeb8) - 8
	y := float32(-22.75)
	if food {
		y += 15
	}
	return [3]float32{width*.5 - (math.Float32frombits(0x4253f8d5) - 8), y, -3.5}
}
func (b *CityBillboard) Clone() *CityBillboard {
	if b == nil {
		return nil
	}
	c := *b
	c.AngleScale = slices.Clone(b.AngleScale)
	c.DistanceScale = slices.Clone(b.DistanceScale)
	for i := range c.Text {
		c.Text[i].Quads = slices.Clone(b.Text[i].Quads)
	}
	for _, m := range []*CityMeter{&c.Food, &c.Production} {
		m.Palette = slices.Clone(m.Palette)
		m.Fractions = slices.Clone(m.Fractions)
	}
	return &c
}

type WorldCity struct {
	Layout          *lsystem.CitySources `json:"-"`
	LayoutOrder     int
	ShowBillboard   bool
	ProxyRadius     float32
	Serial          uint64
	X, Y            int
	PlotSize        float32
	Origin          [3]float32
	BillboardOrigin [3]float32
	Billboard       *CityBillboard
	Effects         CityEffects
	Model           *nap.RestModel `json:"-"`
	Font            *image.NRGBA   `json:"-"`
}
