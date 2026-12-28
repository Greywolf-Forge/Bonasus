package terrain

import (
	"image"
	"slices"
)

func (s *Surface) SameCanvas(t *Surface) bool {
	if s == t {
		return true
	}
	if s == nil || t == nil || s.captureBase != t.captureBase || s.captureFog != t.captureFog || s.initialAlpha != t.initialAlpha || s.relief != t.relief || s.planes != t.planes ||
		s.heightUnavailable != t.heightUnavailable || s.detailScale != t.detailScale ||
		s.riverArt != t.riverArt || !s.sameCanvasFog(t) || !slices.Equal(s.tiles, t.tiles) ||
		!slices.Equal(s.routes, t.routes) || !slices.Equal(s.rivers, t.rivers) || !slices.EqualFunc(s.materials, t.materials, sameMaterial) {
		return false
	}
	if s.water != t.water && (s.water == nil || t.water == nil || *s.water != *t.water) {
		return false
	}
	return true
}

func (s *Surface) SameGlobeBase(t *Surface) bool {
	if s == t {
		return true
	}
	return s.SameCanvas(t) && s.sceneLight.Equal(t.sceneLight) && slices.Equal(s.tileArt, t.tileArt) &&
		slices.EqualFunc(s.plotBodies, t.plotBodies, sameGlobePlot) && slices.EqualFunc(s.features, t.features, func(a, b FeatureInstance) bool {
		return a.Serial == b.Serial && a.Revision == b.Revision
	})
}

func sameGlobePlot(a, b *PlotBody) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Serial != b.Serial || a.Generation != b.Generation || a.At != b.At || a.Point != b.Point ||
		a.ParentFlags != b.ParentFlags || a.GroundFlags != b.GroundFlags || a.Frozen != b.Frozen || a.UnitLight != b.UnitLight {
		return false
	}
	if a.Published == nil || b.Published == nil {
		return a.Published == b.Published
	}
	if a.Published.Current != b.Published.Current {
		return false
	}
	if a.Host == b.Host {
		return true
	}
	return a.Host != nil && b.Host != nil && a.Host.Sun.Equal(b.Host.Sun) && a.Host.UnitLight.Equal(b.Host.UnitLight) && a.Host.MechLight.Equal(b.Host.MechLight)
}

func (s *Surface) SameGroundAssets(other *Surface) bool {
	if s == nil || other == nil || s.relief == nil || s.relief != other.relief || s.captureBase != other.captureBase || s.captureFog != other.captureFog || s.detailScale != other.detailScale || !s.fog.SameCapture(other.fog) {
		return false
	}
	return (s.water == other.water || s.water != nil && other.water != nil && *s.water == *other.water) && slices.EqualFunc(s.materials, other.materials, sameMaterial)
}

func (s *Surface) SameRivers(other *Surface) bool {
	return s.SameGroundAssets(other) && s.riverArt == other.riverArt && slices.Equal(s.rivers, other.rivers)
}

func (s *Surface) SameRoutes(other *Surface) bool {
	return s.SameGroundAssets(other) && s.initialAlpha == other.initialAlpha && slices.Equal(s.routes, other.routes)
}

func (s *Surface) SameGroundPlots(other *Surface, anchors image.Rectangle) bool {
	anchors = anchors.Intersect(s.anchorBounds())
	if anchors.Empty() {
		return true
	}
	size := s.fog.Size()
	wx, wy := s.fog.Wrapping()
	for y := anchors.Min.Y - 1; y < anchors.Max.Y; y++ {
		py := adjacent(y, size.Y, wy)
		for x := anchors.Min.X - 1; x < anchors.Max.X; x++ {
			px := adjacent(x, size.X, wx)
			i := py*size.X + px
			if s.tiles[i] != other.tiles[i] || s.includesPlot(px, py) != other.includesPlot(px, py) {
				return false
			}
		}
	}
	return true
}

func (s *Surface) SamePlotMarks(t *Surface) bool {
	if s == nil || t == nil {
		return s == t
	}
	return s.marks.Equal(t.marks)
}

func (m *PlotMarks) Equal(other *PlotMarks) bool {
	if m == other {
		return true
	}
	return m != nil && other != nil && m.Plots == other.Plots && m.Borders == other.Borders && m.underFeatures == other.underFeatures &&
		slices.Equal(m.view.Plots, other.view.Plots) && slices.Equal(m.view.Borders, other.view.Borders)
}

func sameMaterial(a, b Material) bool {
	if a.Type != b.Type || a.Tag != b.Tag || a.Diffuse != b.Diffuse || a.Grid != b.Grid || a.Detail != b.Detail || a.Order != b.Order || a.Alpha != b.Alpha {
		return false
	}
	for i := range a.Blend {
		if !slices.Equal(a.Blend[i], b.Blend[i]) {
			return false
		}
	}
	return true
}

func (s *Surface) sameCanvasFog(other *Surface) bool {
	if s.captureFog {
		return s.fog.SameCapture(other.fog)
	}
	return s.fog.Same(other.fog)
}
