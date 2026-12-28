// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type BuilderPlan struct {
	Points                             [][3]float32
	Segments                           []BuilderSegment
	Edges                              []BuilderEdge
	Posts                              []BuilderPost
	PostTemplates                      int
	PostOrientation                    int
	UnitLength, MainScale, HeightScale float32
	Shear                              bool
	Acquire                            func(post bool, ordinal int) (WallTemplate, error)
}

type BuilderSegment struct {
	Enabled bool
	Units   int
}

type BuilderEdge struct {
	Enabled   bool
	Selected  int
	Alignment [9]float32
}

type BuilderPost struct {
	Enabled bool
	Offsets [3]float32
}

type BuilderPlacement struct {
	Post              bool
	Ordinal           int
	Rotation          [9]float32
	Center            [3]float32
	Vertices, Normals [][3]float32
}

type builderEntry struct {
	template  builderTemplate
	alignment [9]float32
	source    WallTemplate
}

func (v *builderEntry) acquire(plan *BuilderPlan, src WallBuilderSources, post bool, ordinal int, alignment [9]float32) (*builderTemplate, error) {
	first := v.template.vertices == nil
	if first {
		var err error
		v.source, err = plan.Acquire(post, ordinal)
		if err != nil {
			return nil, err
		}
	} else if v.alignment == alignment {
		return &v.template, nil
	}
	t := v.source
	if !post {
		r, err := lsystem.ComposeInstanceTransform(lsystem.DefinitionTransform{Rotation: alignment, Scale: 1}, lsystem.DefinitionTransform{Rotation: t.Rotation, Scale: 1}, lsystem.DefinitionPrecision24)
		if err != nil {
			return nil, err
		}
		t.Rotation = r.Rotation
	}
	b, err := prepareBuilderTemplate(t, plan.MainScale, post, src)
	if err != nil {
		return nil, err
	}
	if !first {
		b.minimumX = v.template.minimumX
	}
	v.alignment, v.template = alignment, b
	return &v.template, nil
}

func builderPostCenter(at, offset, up [3]float32, n [2]float32) [3]float32 {
	t := [2]float32{n[1], -n[0]}
	for i := range 2 {
		along := float32(pc24.Mul(float64(t[i]), float64(offset[1])))
		normal := float32(pc24.Mul(float64(n[i]), float64(offset[0])))
		at[i] = float32(pc24.Add(float64(along), float64(at[i])))
		at[i] = float32(pc24.Add(float64(at[i]), float64(normal)))
	}
	for i := range at {
		at[i] = float32(pc24.Add(float64(at[i]), float64(float32(pc24.Mul(float64(up[i]), float64(offset[2]))))))
	}
	return at
}

func builderUnits(a, b [3]float32, unitLength float32) (int, float32, error) {
	dx, dy := float64(float32(pc24.Sub(float64(a[0]), float64(b[0])))), float64(float32(pc24.Sub(float64(a[1]), float64(b[1]))))
	length := float32(pc24.Sqrt(pc24.Add(pc24.Mul(dy, dy), pc24.Mul(dx, dx))))
	whole, frac := math.Modf(pc24.Div(float64(length), float64(unitLength)))
	if frac > .5 {
		whole++
	}
	if frac < -.5 {
		whole--
	}
	if !builderFinite(length) || whole > math.MaxInt32 || whole < math.MinInt32 {
		return 0, 0, errors.New("builder segment units exceed signed count")
	}
	return max(1, int(whole)), length, nil
}

func (p *BuilderPlan) candidates(buf []int, selected, remaining int) ([]int, error) {
	buf = buf[:0]
	if selected != -1 {
		if selected < 0 || selected >= len(p.Segments) {
			return nil, fmt.Errorf("builder forced segment %d outside rows", selected)
		}
		return append(buf, selected), nil
	}
	best := 0
	for i, s := range p.Segments {
		if !s.Enabled || s.Units > remaining || s.Units <= 0 || s.Units < best {
			continue
		}
		if s.Units > best {
			best = s.Units
			buf = buf[:0]
		}
		buf = append(buf, i)
	}
	if len(buf) == 0 {
		return nil, fmt.Errorf("no builder row fits %d remaining units", remaining)
	}
	return buf, nil
}

func (p *BuilderPlan) Generate(src WallBuilderSources) ([]BuilderPlacement, error) {
	points := p.Points
	if len(points) < 2 || len(p.Edges) != len(points)-1 || p.PostTemplates < 0 || p.PostTemplates > math.MaxUint16 || p.Acquire == nil || src.Draw == nil ||
		!builderFinite(p.UnitLength) || p.UnitLength == 0 || !builderFinite(p.MainScale) || !builderFinite(p.HeightScale) ||
		!builderFinitePoint(src.WorldUp) || !builderFinitePoint(src.CenterReference) || !builderFinitePoint(src.ResetTranslation) {
		return nil, errors.New("incomplete builder path, controls or live source owners")
	}
	for _, v := range src.ResetRotation {
		if !builderFinite(v) {
			return nil, errors.New("nonfinite builder reset rotation")
		}
	}
	for _, v := range points {
		if !builderFinitePoint(v) {
			return nil, errors.New("nonfinite builder contour")
		}
	}
	path := builderPath{points, wallSeam(points, 2)}
	posts := len(points)
	if path.closed {
		posts--
	}
	if len(p.Posts) < posts {
		return nil, errors.New("ordered post controls do not cover builder path")
	}
	draw := func(bound int) (int, error) {
		if bound <= 0 || bound > math.MaxUint16 {
			return 0, fmt.Errorf("invalid builder draw bound %d", bound)
		}
		n, err := src.Draw(uint16(bound))
		if err != nil {
			return 0, err
		}
		if int(n) >= bound {
			return 0, fmt.Errorf("builder draw %d outside [0,%d)", n, bound)
		}
		return int(n), nil
	}
	var out []BuilderPlacement
	postEntries := make([]builderEntry, p.PostTemplates)
	addPost := func(i int) error {
		control := p.Posts[i]
		if !control.Enabled {
			return nil
		}
		idx, err := draw(p.PostTemplates)
		if err != nil {
			return err
		}
		source, err := postEntries[idx].acquire(p, src, true, idx, src.ResetRotation)
		if err != nil {
			return err
		}
		n := path.bisector(i)
		r := src.ResetRotation
		switch p.PostOrientation {
		case 1:
			r = builderColumns([2]float32{n[1], -n[0]}, n, src.WorldUp)
		case 2:
			r = builderColumns(path.tangent(i), path.normal(i), src.WorldUp)
		}
		v := slices.Clone(source.vertices)
		for j := range v {
			v[j][2] = float32(pc24.Mul(float64(p.HeightScale), float64(v[j][2])))
			if !builderFinite(v[j][2]) {
				return errors.New("nonfinite builder post height")
			}
		}
		center := builderPostCenter(points[i], control.Offsets, src.WorldUp, n)
		if !builderFinitePoint(center) {
			return errors.New("nonfinite builder post center")
		}
		out = append(out, BuilderPlacement{Post: true, Ordinal: idx, Rotation: r, Center: center, Vertices: v, Normals: source.normals})
		return nil
	}
	segments := make([]builderEntry, len(p.Segments))
	var candidates []int
	for i, edge := range p.Edges {
		a, b := points[i], points[i+1]
		total, length, err := builderUnits(a, b, p.UnitLength)
		if err != nil {
			return nil, err
		}
		t, n := path.tangent(i), path.normal(i)
		rotation := builderColumns(t, n, src.WorldUp)
		for done := 0; edge.Enabled && done < total; {
			remaining := total - done
			candidates, err = p.candidates(candidates, edge.Selected, remaining)
			if err != nil {
				return nil, fmt.Errorf("builder edge %d: %w", i, err)
			}

			index, err := draw(len(candidates))
			if err != nil {
				return nil, err
			}
			idx := candidates[index]
			used := p.Segments[idx].Units
			if edge.Selected != -1 {
				used = remaining
			}
			props := builderPieceAt(a, b, done, used, total, length)
			var shear *[2][2]float32
			if p.Shear {
				shear = &[2][2]float32{{0, 1}, {0, 1}}
				if done == 0 {
					shear[0] = builderFrameDirection(path.miter(i), t, n)
				}
				if used == remaining {
					shear[1] = builderFrameDirection(path.miter(i+1), t, n)
				}
				for _, d := range shear {
					if !builderFinite(d[0]) || !builderFinite(d[1]) {
						return nil, errors.New("undefined builder join")
					}
				}
			}
			model, err := segments[idx].acquire(p, src, false, idx, edge.Alignment)
			if err != nil {
				return nil, err
			}
			verts, err := model.segment(props, p.HeightScale, shear)
			if err != nil {
				return nil, err
			}
			out = append(out, BuilderPlacement{Ordinal: idx, Vertices: verts, Center: props.center, Rotation: rotation, Normals: model.normals})
			done += used
		}
		if err := addPost(i); err != nil {
			return nil, err
		}
	}
	if !path.closed {
		if err := addPost(len(points) - 1); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p BuilderPlacement) Place(center [3]float32) (WallPart, error) {
	for i, v := range p.Vertices {
		p.Vertices[i] = pc24.TransformPoint(p.Rotation, v, &center)
		if !builderFinitePoint(p.Vertices[i]) {
			return WallPart{}, errors.New("nonfinite placed builder vertex")
		}
	}
	normals := make([][3]float32, len(p.Normals))
	for i, v := range p.Normals {
		normals[i] = pc24.TransformPoint(p.Rotation, v, nil)
		if !builderFinitePoint(normals[i]) {
			return WallPart{}, errors.New("nonfinite placed builder normal")
		}
	}
	return WallPart{Post: p.Post, Center: center, Vertices: p.Vertices, Normals: normals}, nil
}
