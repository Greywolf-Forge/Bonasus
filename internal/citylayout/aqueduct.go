// SPDX-License-Identifier: MIT
package citylayout

import (
	"errors"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (repo *Repository) aqueduct(src *lsystem.CitySources, h *terrain.Relief, region *lsystem.Region, crt *graphicscrt.Stream, publish func(lsystem.Circle) error) (source, string, error) {
	if publish == nil {
		return source{}, "", errors.New("missing city spatial publisher")
	}
	site := presentation.AqueductSite{
		Sources: src.Aqueduct, Origin: src.BodyOrigin, Plot: src.Plot, Water: h.WaterElevation(),
		Terrain: func(p [2]float32) (float32, error) { return h.HeightAt([3]float32{p[0], p[1], 0}, false) },
		Allows:  region.Allows,
		Append: func(c lsystem.Circle) error {
			if err := region.AppendInput(c.Center, c.Radius); err != nil {
				return err
			}
			return publish(c)
		},
		Refresh: func() error { return region.RebuildInputAt(math.MaxFloat32, lsystem.DefinitionPrecision24) },
	}
	points, err := presentation.BuildAqueductPath(site, crt)
	if err != nil {
		return source{}, "", err
	}
	return repo.aqueductModel(points, src.Aqueduct)
}

func (repo *Repository) aqueductModel(points [][3]float32, src *lsystem.CityAqueductSources) (source, string, error) {
	if len(points) < 2 || presentation.BuilderClosedXYZ(points) {
		return source{}, "", errors.New("aqueduct requires two distinct open endpoints")
	}
	p := presentation.BuilderPlan{Points: points, UnitLength: src.MinLength, MainScale: src.MainScale, HeightScale: src.HeightScale,
		PostTemplates: 1, Shear: true, Segments: []presentation.BuilderSegment{{Enabled: true, Units: 1}, {Units: 1}},
		Edges: make([]presentation.BuilderEdge, len(points)-1), Posts: make([]presentation.BuilderPost, len(points))}
	for i := range p.Edges {
		p.Edges[i] = presentation.BuilderEdge{Enabled: true, Selected: -1, Alignment: identity().Rotation}
	}
	s, c := pc24.SinCos(float64(float32(math.Pi)))
	p.Edges[0].Selected = 1
	p.Edges[0].Alignment = [9]float32{c, s, 0, -s, c, 0, 0, 0, 1}
	s, c = pc24.SinCos(0)
	last := len(p.Edges) - 1
	p.Edges[last].Selected = 1
	p.Edges[last].Alignment = [9]float32{c, s, 0, -s, c, 0, 0, 0, 1}
	p.Posts[0] = presentation.BuilderPost{Enabled: true, Offsets: [3]float32{0, -1, 1}}
	p.Posts[len(p.Posts)-1] = presentation.BuilderPost{Enabled: true, Offsets: [3]float32{0, 6, 1}}
	return repo.buildChain(p, []string{src.Segment, src.Endpiece}, []string{src.Well})
}

func seedCityRegion(circles []lsystem.Circle, margin float32, p lsystem.DefinitionPrecision) (*lsystem.Region, error) {
	var region lsystem.Region
	for _, c := range circles {
		if err := region.AppendInput(c.Center, c.Radius); err != nil {
			return nil, err
		}
	}
	if err := region.RebuildInputAt(margin, p); err != nil {
		return nil, err
	}
	return &region, nil
}
