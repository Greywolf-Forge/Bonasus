// SPDX-License-Identifier: MIT
package session

import (
	"slices"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/save"
)

type strategyLines struct {
	saved          save.MapLines
	drawing        bool
	revision       uint64
	hidden         bool
	base, combined *presentation.PlotIndicators
}

func (s *strategyLines) begin(owner int32, slots int, p [3]float32) {
	s.finish()
	s.saved.LastGroup++
	s.drawing = true
	s.segment(owner, slots, p)
}
func (s *strategyLines) segment(owner int32, slots int, p [3]float32) {
	s.saved.LastID++
	visible := make([]byte, slots)
	visible[owner] = 1
	s.saved.Rows = append(s.saved.Rows, save.MapLine{Visible: visible, Owner: owner, ID: s.saved.LastID, Group: s.saved.LastGroup, Points: [][3]float32{p}})
	s.revision++
}
func (s *strategyLines) finish() {
	if !s.drawing {
		return
	}
	s.drawing = false
	s.finishSegment()
}
func (s *strategyLines) finishSegment() {
	n := len(s.saved.Rows)
	row := &s.saved.Rows[n-1]
	if len(row.Points) < 2 {
		s.saved.Rows[n-1] = save.MapLine{}
		s.saved.Rows = s.saved.Rows[:n-1]
		s.revision++
		return
	}

	points := row.Points
	if len(points) <= 4 {
		return
	}
	kept := points[:2]
	for _, p := range points[2 : len(points)-2] {
		prev := kept[len(kept)-1]
		x, y, z := p[0]-prev[0], p[1]-prev[1], p[2]-prev[2]
		if x*x+y*y+z*z >= 20*20 {
			kept = append(kept, p)
		}
	}
	row.Points = append(kept, points[len(points)-2:]...)
	if len(row.Points) != len(points) {
		s.revision++
	}
}

func (s *strategyLines) move(point [3]float32, span [2]float32) {
	if !s.drawing {
		return
	}
	row := &s.saved.Rows[len(s.saved.Rows)-1]
	a := row.Points[len(row.Points)-1]
	if point == a {
		return
	}
	end := point
	for k, w := range span {
		if w <= 0 {
			continue
		}
		if end[k]-a[k] > w/2 {
			end[k] -= w
		} else if end[k]-a[k] < -w/2 {
			end[k] += w
		}
	}
	for range 2 {
		axis, t, shift := -1, float32(2), float32(0)
		for k, w := range span {
			if w <= 0 || end[k] == point[k] || end[k] == a[k] {
				continue
			}
			delta := w
			if end[k] < 0 {
				delta = -w
			}
			if f := (delta/2 - a[k]) / (end[k] - a[k]); f >= 0 && f < t && f <= 1 {
				axis, t, shift = k, f, delta
			}
		}
		if axis < 0 {
			break
		}
		edge := a
		for k := range edge {
			edge[k] += t * (end[k] - a[k])
		}
		edge[axis] = shift / 2
		owner, slots := row.Owner, len(row.Visible)
		if edge != a {
			row.Points = append(row.Points, edge)
		}
		s.finishSegment()
		edge[axis] -= shift
		a = edge
		end[axis] = point[axis]
		s.segment(owner, slots, a)
		row = &s.saved.Rows[len(s.saved.Rows)-1]
	}

	if end != a {
		row.Points = append(row.Points, end)
		s.revision++
	}
}
func (s *strategyLines) erase(owner int32) {
	s.finish()
	s.saved.Rows = slices.DeleteFunc(s.saved.Rows, func(l save.MapLine) bool { return l.Owner == owner })
	s.revision++
}

func (s *strategyLines) eraseAt(owner int32, view presentation.MapProjection, x, y int) bool {
	s.finish()
	for _, row := range s.saved.Rows {
		if row.Owner != owner {
			continue
		}
		line := presentation.StrategyLine{Points: row.Points}
		for span := range line.Ribbon(view) {
			if span.Contains(float32(x), float32(y)) {
				s.saved.Rows = slices.DeleteFunc(s.saved.Rows, func(l save.MapLine) bool {
					return l.Owner == owner && l.Group == row.Group
				})
				s.revision++
				return true
			}
		}
	}
	return false
}

func (s *strategyLines) overlay(base *presentation.PlotIndicators, viewer func() (int32, error), color func(int32) ([4]float32, error)) (*presentation.PlotIndicators, error) {
	if s.hidden || len(s.saved.Rows) == 0 {
		s.base, s.combined = nil, nil
		return base, nil
	}
	player, err := viewer()
	if err != nil {
		return nil, err
	}
	if old := s.combined; old != nil && base == s.base && old.LineRevision == s.revision && old.LineViewer == player {
		return old, nil
	}
	var v presentation.PlotIndicators
	if base != nil {
		v = *base
	}
	v.LineRevision, v.LineViewer = s.revision, player
	for _, line := range s.saved.Rows {
		if len(line.Points) < 2 || line.Owner != player && line.Visible[player] == 0 {
			continue
		}
		c, err := color(line.Owner)
		if err != nil {
			return nil, err
		}
		v.Lines = append(v.Lines, presentation.StrategyLine{Color: c, Points: slices.Clone(line.Points)})
	}
	s.base, s.combined = base, &v
	return &v, nil
}
