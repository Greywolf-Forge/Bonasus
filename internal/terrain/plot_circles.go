// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/async"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"errors"
	"slices"
)

type circleCell struct{ x, y, half float32 }

func circleCellFor(width, height int, size float32, descriptor lsystem.SceneBound) circleCell {

	ends := func(plots int) (float32, float32) {
		count, step := float64(plots), float64(size)
		low := pc24.Sub(pc24.Mul(pc24.Mul(count, step), -.5), step)
		high := pc24.Mul(pc24.Add(pc24.Mul(count, .5), 1), step)
		return float32(low), float32(high)
	}
	x0, x1 := ends(width)
	y0, y1 := ends(height)
	n := circleCell{x: (x0 + x1) * .5, y: (y0 + y1) * .5, half: max(x1-x0, y1-y0) * .5}
	x, y, r := descriptor.Center[0], descriptor.Center[1], descriptor.Radius
	if x < x0 || x > x1 || y < y0 || y > y1 || r >= 2*n.half || r <= .1 {
		return n
	}
	for level := 1; level < 8; level++ {
		h := n.half * .5
		dx, dy := h, h
		if x <= n.x {
			dx = -h
		}
		if y <= n.y {
			dy = -h
		}
		child := circleCell{n.x + dx, n.y + dy, h}
		extent := 2 * h
		if child.x-extent > x-r || child.x+extent < x+r || child.y-extent > y-r || child.y+extent < y+r {
			break
		}
		n = child
	}
	return n
}

func (n circleCell) candidate(d lsystem.SceneBound, at [2]float32, radius float32) bool {
	extent := 2 * n.half
	lx, hx := at[0]-radius, at[0]+radius
	ly, hy := at[1]-radius, at[1]+radius
	if lx > n.x+extent || hx < n.x-extent || ly > n.y+extent || hy < n.y-extent {
		return false
	}
	if lx >= n.x-extent && hx <= n.x+extent && ly >= n.y-extent && hy <= n.y+extent {
		return true
	}
	dx, dy := float64(d.Center[0]-at[0]), float64(d.Center[1]-at[1])
	r := pc24.Add(float64(radius), float64(d.Radius))
	return pc24.Add(pc24.Mul(dy, dy), pc24.Mul(dx, dx)) <= pc24.Mul(r, r)
}

type PlotCircleMember struct {
	Owner            uint64
	Descriptor, Body lsystem.SceneBound
	Records          []lsystem.Circle
	cell             circleCell
}

type PlotCircleView []*PlotCircleMember

func (v PlotCircleView) Query(at [2]float32, radius float32, mask uint32, enabled bool) []lsystem.Circle {
	if !enabled {
		mask &^= 1
	}
	if mask == 0 {
		return nil
	}
	var results []lsystem.Circle
	for _, owner := range v {
		if !owner.cell.candidate(owner.Descriptor, at, radius) {
			continue
		}
		for _, c := range owner.Records {
			if int32(c.Kind&mask) <= 0 {
				continue
			}
			dx, dy := float64(at[0]-c.Center[0]), float64(at[1]-c.Center[1])
			distance := pc24.Add(pc24.Mul(dy, dy), pc24.Mul(dx, dx))
			radii := pc24.Add(pc24.Mul(float64(c.Radius), float64(c.Radius)), pc24.Mul(float64(radius), float64(radius)))
			if pc24.Sub(distance, radii) <= 0 {
				results = append(results, c)
			}
		}
	}
	return results
}

type PlotCircleChange struct {
	Before, After *PlotCircleMember
	Notify        lsystem.SceneBound
}

type PlotCircleRegistry struct {
	view   PlotCircleView
	events async.Journal[PlotCircleChange]
}

func (r *PlotCircleRegistry) Query(at [2]float32, radius float32) []lsystem.Circle {
	return r.view.Query(at, radius, 4, true)
}

func (r *PlotCircleRegistry) Set(owner uint64, descriptor, body lsystem.SceneBound, records []lsystem.Circle, width, height int, size float32) {
	r.SetAt(owner, descriptor, body, body, records, width, height, size)
}

func (r *PlotCircleRegistry) SetAt(owner uint64, descriptor, body, notify lsystem.SceneBound, records []lsystem.Circle, width, height int, size float32) {
	var previous, next *PlotCircleMember
	i := 0
	for i < len(r.view) && r.view[i].Owner < owner {
		i++
	}
	exists := i < len(r.view) && r.view[i].Owner == owner
	if exists {
		previous = r.view[i]
	}
	if records != nil {
		next = &PlotCircleMember{Owner: owner, Descriptor: descriptor, Body: body, Records: slices.Clone(records), cell: circleCellFor(width, height, size, descriptor)}
	}
	if previous == nil && next == nil {
		return
	}
	v := make(PlotCircleView, 0, len(r.view)+1)
	v = append(v, r.view[:i]...)
	if next != nil {
		v = append(v, next)
	}
	if exists {
		i++
	}
	r.view = append(v, r.view[i:]...)
	if next == nil {
		notify = previous.Body
	}
	r.events.Post(PlotCircleChange{Before: previous, After: next, Notify: notify})
}

func (r *PlotCircleRegistry) Remove(id uint64) {
	r.Set(id, lsystem.SceneBound{}, lsystem.SceneBound{}, nil, 0, 0, 0)
}

func (r *PlotCircleRegistry) UpdateBody(owner uint64, body lsystem.SceneBound) {
	for i, member := range r.view {
		if member.Owner != owner {
			continue
		}
		next := *member
		next.Body = body
		r.view = slices.Clone(r.view)
		r.view[i] = &next
		return
	}
}

func (s *Surface) WithPlotCircles(r *PlotCircleRegistry, defaultRadius float32) *Surface {
	v := *s
	v.forestDefaultRadius = defaultRadius
	v.plotCircleJournal = &r.events
	v.plotCircleMark = r.events.Mark()
	v.plotCircleView = r.view
	return &v
}

func (s *Surface) ForestPlotCuts(b lsystem.SceneBound, enabled bool) []lsystem.Circle {
	return s.plotCircleView.Query([2]float32{b.Center[0], b.Center[1]}, b.Radius, 1, enabled)
}

func (s *Surface) PlotCircleChanges() ([]PlotCircleChange, error) {
	if s.plotCircleJournal == nil {
		return nil, nil
	}
	return s.plotCircleJournal.TakeThrough(s.plotCircleMark)
}

func (s *Surface) NotifiedForestCuts(b lsystem.SceneBound, origin [3]float32, old []lsystem.Circle, changes []PlotCircleChange, enabled bool) []lsystem.Circle {
	if len(changes) == 0 {
		return old
	}
	descriptor := b
	if descriptor.Radius < 1 {
		descriptor = lsystem.SceneBound{Center: origin, Radius: s.forestDefaultRadius}
	}
	width, height := s.relief.PlotDimensions()
	cell := circleCellFor(width, height, s.relief.PlotSize(), descriptor)
	at := [2]float32{b.Center[0], b.Center[1]}
	for i := len(changes) - 1; i >= 0; i-- {
		q := changes[i].Notify
		if !cell.candidate(descriptor, [2]float32{q.Center[0], q.Center[1]}, q.Radius) {
			continue
		}
		if i == len(changes)-1 {
			return s.ForestPlotCuts(b, enabled)
		}

		v := slices.Clone(s.plotCircleView)
		for j := len(changes) - 1; j > i; j-- {
			c := changes[j]
			id := c.After
			if id == nil {
				id = c.Before
			}
			k := 0
			for k < len(v) && v[k].Owner < id.Owner {
				k++
			}
			if k < len(v) && v[k].Owner == id.Owner {
				v = slices.Delete(v, k, k+1)
			}
			if c.Before != nil {
				v = slices.Insert(v, k, c.Before)
			}
		}
		return v.Query(at, b.Radius, 1, enabled)
	}
	return old
}

func (b *PlotBody) FinalizePlotGeometry(v *PlotLayout) (parent, ground nap.PlotCurrentBounds, reason string, err error) {
	if v.Current != nil {
		parent, err = v.Current.Parent.CurrentBounds()
		if err != nil {
			return
		}
		ground, err = v.Current.Ground.CurrentBounds()
		return
	}
	world := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Translation: b.Point, Scale: 1}
	var shadow, buildings nap.PlotCurrentBounds
	parent.Selected.Center, parent.AfterGeometry.Center, parent.BeforeActor.Center, parent.Full.Center = b.ParentBound.Center, b.ParentBound.Center, b.ParentBound.Center, b.ParentBound.Center
	ground.Selected.Center, ground.AfterGeometry.Center, ground.BeforeActor.Center, ground.Full.Center = b.GroundBound.Center, b.GroundBound.Center, b.GroundBound.Center, b.GroundBound.Center
	appendBound := func(attachment string, value nap.PlotCurrentBounds) error {
		switch attachment {
		case nap.PlotShadow:
			return shadow.Append(value)
		case nap.PlotBuildings:
			return buildings.Append(value)
		case nap.PlotGround:
			return ground.Append(value)
		default:
			return errors.New("unknown plot attachment")
		}
	}
	for phase, rows := range v.modelSlots() {
		for index, a := range rows {
			if phase == 1 {
				if a.PlacedModel == nil {
					return parent, ground, "Plot metadata requires fallback wrapper CURRENT", nil
				}
				if a.Riverside || a.Goody || a.FacingDegrees != 0 || a.LocalHeight != 0 || a.LocalOffset != [2]float32{} {
					return parent, ground, "Plot fallback requires its additional placement or goody operation", nil
				}
				state, pending, e := a.PlacedModel.FallbackWrapperCurrent(b.Frozen, world, a.ArtScale, a.GlobalScale)
				rows[index].CutTrees = state.CutTrees
				if pending != "" || e != nil {
					return parent, ground, pending, e
				}
				if e := buildings.Append(reachedLegacyPlotBounds(state.Bounds, v.ParentContour, v.ParentNodes)); e != nil {
					return parent, ground, "", e
				}
				continue
			}
			if a.PlacedModel == nil {
				return parent, ground, "Plot metadata requires source CURRENT", nil
			}
			attachment := nap.PlotBuildings
			if a.Piece != nil {
				attachment = a.Piece.Attachment
			}
			var bound nap.PlotCurrentBounds
			var pending string
			var e error
			if a.Metadata != nil {
				bound, e = a.Metadata.CurrentBounds()
			} else if x := a.Replacement; x != nil {
				w, e := lsystem.ComposeSceneWorldTransform(world, x.Local, lsystem.DefinitionPrecision24)
				if e != nil {
					return parent, ground, "", e
				}
				b, e := lsystem.TransformSceneBound(x.Bound, w, lsystem.DefinitionPrecision24)
				if e != nil {
					return parent, ground, "", e
				}
				bound = nap.PlotCurrentBounds{Selected: b, AfterGeometry: b, BeforeActor: b, Full: b}
			} else {
				if a.Piece == nil {
					cuts, reason, err := a.PlacedModel.WholePlacedCuts(a.Placement, world, a.AlignedLocals())
					rows[index].CutTrees, a.CutTrees = cuts, cuts
					if err != nil || reason != "" {
						return parent, ground, reason, err
					}
				}
				bound, pending, e = a.PlacedModel.PieceRegisteredCurrent(a.Piece, a.Placement, world, a.AlignedLocals(), a.CutTrees)
			}
			if e != nil || pending != "" {
				return parent, ground, pending, e
			}
			if a.Metadata == nil {
				bound = reachedLegacyPlotBounds(bound, v.ParentContour, v.ParentNodes)
			}
			if e = appendBound(attachment, bound); e != nil {
				return parent, ground, "", e
			}
		}
	}
	for _, batch := range v.Joined {
		bound, e := lsystem.TransformSceneBound(batch.Bound, world, lsystem.DefinitionPrecision24)
		if e != nil {
			return parent, ground, "", e
		}
		if e = appendBound(batch.Attachment, nap.PlotCurrentBounds{Selected: bound, AfterGeometry: bound, BeforeActor: bound, Full: bound}); e != nil {
			return parent, ground, "", e
		}
	}
	if err = parent.Append(shadow); err == nil {
		err = parent.Append(buildings)
	}
	return parent, ground, "", err
}

func reachedLegacyPlotBounds(b nap.PlotCurrentBounds, geometry, nodes bool) nap.PlotCurrentBounds {
	if !geometry {
		b.AfterGeometry = b.Selected
	}
	if !nodes {
		b.BeforeActor = b.AfterGeometry
	}
	return b
}
