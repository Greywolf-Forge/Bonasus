package terrain

import (
	"image"
	"slices"
)

type YieldAmount struct{ Type, Count int }

type YieldSymbol struct {
	Serial                 uint64
	At                     image.Point
	Point                  [3]float32
	Scale, Alpha, PlotSize float32
	Offset, Maximum        int
	Yields                 []YieldAmount
}

type YieldLayer struct{ rows []YieldSymbol }

func cloneYields(rows []YieldSymbol) []YieldSymbol {
	result := slices.Clone(rows)
	for i := range result {
		result[i].Yields = slices.Clone(result[i].Yields)
	}
	return result
}

func NewYieldLayer(rows []YieldSymbol) *YieldLayer {
	if len(rows) == 0 {
		return nil
	}
	return &YieldLayer{rows: cloneYields(rows)}
}

func (s *Surface) WithYieldLayer(layer *YieldLayer) *Surface {
	if s.captureBase || s.yieldSymbols == layer {
		return s
	}
	result := *s
	result.yieldSymbols = layer
	return &result
}

func (s *Surface) SameYieldSymbols(other *Surface) bool {
	return other != nil && s.yieldSymbols == other.yieldSymbols
}

func (s *Surface) YieldSymbols() []YieldSymbol {
	if s.yieldSymbols == nil {
		return nil
	}
	return cloneYields(s.yieldSymbols.rows)
}
