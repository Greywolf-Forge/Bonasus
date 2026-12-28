// SPDX-License-Identifier: MIT
package citylayout

import (
	"errors"
	"io/fs"
	"math"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type GateReport struct {
	Traced, Simplified int
	Routes, Lines      int
	Gates, Matched     int
	GateArt            string
	WonderParts        int
	WonderGateArt      string
}

type wallBuild struct {
	site   wallSite
	report GateReport
	gates  []wallGate
	empty  string
	wonder *gatePlacement
}

func (repo *Repository) gateFile(name string) (string, error) {
	if name == "" {
		return "", nil
	}
	file, src, err := repo.Catalog.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if err = file.Close(); err != nil {
		return "", err
	}
	if src.Archive != "" || src.Layer != repo.Catalog.ModName() {
		return "", nil
	}
	return name, nil
}
func (repo *Repository) gateArt(mask, fallback string) (string, error) {
	i := strings.LastIndexAny(mask, "/\\") + 1
	const prefix = "wall%1_"
	if len(mask) > i+len(prefix) && strings.EqualFold(mask[i:i+len(prefix)], prefix) {
		choice, err := repo.gateFile(mask[:i] + "gate01_" + mask[i+len(prefix):])
		if err != nil || choice != "" {
			return choice, err
		}
	}
	return repo.gateFile(fallback)
}

func (repo *Repository) editOutline(b *wallBuild, src *lsystem.CitySources, node *lsystem.Instance, ref lsystem.ArtRefDefinition, surface *terrain.Surface, relief *terrain.Relief, points []xy) ([]xy, error) {
	v := src.Wall
	if v.Override || v.Outline == nil || v.Outline.Tolerance <= 0 || len(points) < 5 || distance(points[0], points[len(points)-1]) > .01 {
		return points, nil
	}
	r := points[:len(points)-1]
	step := float32(1e30)
	for i, p := range r {
		if d := distance(p, r[(i+1)%len(r)]); d > .001 {
			step = min(step, d)
		}
	}
	if step >= 1e30 {
		return points, nil
	}
	s := &b.site
	s.CityWallOutline = v.Outline
	s.origin = xy{src.BodyOrigin[0], src.BodyOrigin[1]}
	s.orient(node.Transform.Rotation)
	s.height = func(p xy, clamp bool) (float32, error) { return relief.HeightAt([3]float32{p[0], p[1], 0}, clamp) }
	s.nearRiver = surface.NearRiver
	b.report.Traced = len(r)
	r, err := s.smooth(r)
	if err != nil {
		return nil, err
	}
	b.report.Simplified = len(r)
	if s.GateWidth > 0 {
		mask := v.SegmentMask
		if name, ok := lsystem.CityScalarText(ref.Attributes, "szWallArtFile"); ok {
			mask = name
		}
		b.report.GateArt, err = repo.gateArt(mask, s.GateArt)
		if err != nil {
			return nil, err
		}
		if b.report.GateArt != "" {
			lines, err := s.roads(v.Roads, src.PlotSize)
			if err != nil {
				return nil, err
			}
			b.report.Routes, b.report.Lines = len(v.Roads), len(lines)
			r, b.gates, err = s.gates(r, lines)
			if err != nil {
				return nil, err
			}
			b.report.Gates = len(b.gates)
			if v.HasGateWonder {
				b.empty, err = repo.gateFile(s.EmptyArt)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return append(r, r[0]), nil
}

func horizontal(p [3]float32) xy { return xy{p[0], p[1]} }

type gatePlacement struct {
	at     xy
	facing float32
}

func (b *wallBuild) selectGates(p *presentation.BuilderPlan, segments []string, hasWonder bool) []string {
	if len(b.gates) == 0 {
		return segments
	}
	addTemplate := func(path string) int {
		p.Segments = append(p.Segments, presentation.BuilderSegment{Units: 1})
		segments = append(segments, path)
		return len(segments) - 1
	}
	index := addTemplate(b.report.GateArt)
	minSize, maxSize := .6*b.site.GateWidth*b.site.Cell, 1.6*b.site.GateWidth*b.site.Cell
	var area float32
	for i := range p.Edges {
		area += det(horizontal(p.Points[i]), horizontal(p.Points[i+1]))
	}
	sign := float32(1)
	if area < 0 {
		sign = -1
	}
	rank, north, winner := -1, float32(-2), -1
	for _, gate := range b.gates {
		center := sub(gate.Center, b.site.origin)
		best, edge := b.site.Cell, -1
		for i := range p.Edges {
			a, d := horizontal(p.Points[i]), horizontal(p.Points[i+1])
			if n := distance(a, d); n < minSize || n > maxSize {
				continue
			}
			if dist := distance(midpoint(a, d), center); dist < best {
				edge, best = i, dist
			}
		}
		if edge < 0 {
			continue
		}
		p.Edges[edge].Selected = index
		b.report.Matched++
		if !hasWonder {
			continue
		}
		a, d := horizontal(p.Points[edge]), horizontal(p.Points[edge+1])
		m := midpoint(a, d)
		n := float32(-1)
		if size := length(m); size > .01 {
			n = m[1] / size
		}
		r := 0
		if gate.Inline {
			r = 1
		}
		if r > rank || r == rank && n > north {
			rank, north, winner = r, n, edge
			facing := mul(right(sub(d, a)), sign)
			b.wonder = &gatePlacement{add(b.site.origin, m), float32(math.Atan2(float64(facing[1]), float64(facing[0])))}
		}
	}
	if winner >= 0 && b.empty != "" {
		p.Edges[winner].Selected = addTemplate(b.empty)
		b.report.WonderGateArt = b.empty
		stop := func(i int) {
			if i < len(p.Posts) {
				p.Posts[i].Enabled = false
			}
		}
		stop(winner)
		stop(winner + 1)
		last := len(p.Points) - 1
		if winner+1 == last && abs(p.Points[0][0]-p.Points[last][0]) < .01 && abs(p.Points[0][1]-p.Points[last][1]) < .01 {
			stop(0)
		}
	}
	return segments
}

type gatePart struct {
	index     int
	model     lsystem.DefinitionTransform
	placement lsystem.CityModelPlacementInput
}

func (b *wallBuild) placeWonder(parts []Part, pending []gatePart, p lsystem.DefinitionPrecision) error {
	gate := b.wonder
	if gate == nil {
		return nil
	}

	angle := float64(gate.facing) - 1.5707963268 - .7853981634 + float64(b.site.WonderRotation)*.01745329252
	sn, co := math.Sincos(angle)
	c, s := float32(co), float32(sn)
	for _, q := range pending {
		in := q.placement
		from, err := b.site.height(horizontal(in.Anchor), false)
		if err != nil {
			return err
		}
		to, err := b.site.height(gate.at, false)
		if err != nil {
			return err
		}
		in.Anchor[0], in.Anchor[1] = gate.at[0], gate.at[1]
		in.ArtRefRotation = [9]float32{c, -s, 0, s, c, 0, 0, 0, 1}
		local, err := lsystem.ComposeCityModelTransform(q.model, in, p)
		if err != nil {
			return err
		}
		local.Translation[2] = parts[q.index].Local.Translation[2] + (to - from)
		if err := lsystem.ValidateInstanceTransform(local); err != nil {
			return err
		}
		parts[q.index].Local = local
		b.report.WonderParts++
	}
	return nil
}
