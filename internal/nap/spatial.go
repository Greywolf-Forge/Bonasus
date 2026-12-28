package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
	"math"
	"strings"
)

type SpatialModel struct{ nodes []spatialNode }
type spatialNode struct {
	parent    int
	children  []int
	local     lsystem.DefinitionTransform
	data      *lsystem.SceneBound
	cuts      int
	billboard bool
}
type SpatialBody struct {
	Bound   lsystem.SceneBound
	Circles []lsystem.Circle
}

func spatialModel(records []NIFRecordRange, root int32, shapes []RestShape) (*SpatialModel, error) {
	bounds := make(map[uint32]lsystem.SceneBound, len(shapes))
	for _, s := range shapes {
		q := s.Data.Bounds
		bounds[s.Object] = lsystem.SceneBound{Center: [3]float32{q.Center.X, q.Center.Y, q.Center.Z}, Radius: q.Radius}
	}
	type entry struct {
		index  int32
		parent int
	}
	stack := []entry{{root, -1}}
	m := new(SpatialModel)
	for len(stack) > 0 {
		next := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := records[next.index]
		v := n.Local
		if v == nil {
			return nil, errors.New("spatial object lacks local transform")
		}
		s := spatialNode{parent: next.parent, billboard: n.BillboardMode != nil, local: lsystem.DefinitionTransform{Rotation: [9]float32(v.Rotation), Scale: v.Scale, Translation: [3]float32{v.Translation.X, v.Translation.Y, v.Translation.Z}}}
		if bound, ok := bounds[n.Index]; ok {
			s.data = &bound
		}
		index := len(m.nodes)
		if next.parent >= 0 {
			p := &m.nodes[next.parent]
			p.children = append(p.children, index)
		}
		for _, q := range n.References {
			if q.Value < 0 || !strings.HasPrefix(q.Role, "extra[") {
				continue
			}
			extra := records[q.Value]
			if extra.Type != "NiStringExtraData" {
				continue
			}
			text, _, _ := strings.Cut(extra.ExtraString, "\x00")
			for _, word := range strings.FieldsFunc(text, func(c rune) bool { return c == ' ' || c == '\n' || c == '\r' || c == '\t' }) {
				if strings.EqualFold(word, "CutTree") {
					s.cuts++
				}
			}
		}
		m.nodes = append(m.nodes, s)
		for i := len(n.References) - 1; i >= 0; i-- {
			q := n.References[i]
			if q.Value >= 0 && strings.HasPrefix(q.Role, "child[") {
				stack = append(stack, entry{q.Value, index})
			}
		}
	}
	return m, nil
}

func (m *SpatialModel) At(point [3]float32, quarter int) (SpatialBody, error) {
	var result SpatialBody
	if m == nil || len(m.nodes) == 0 || quarter < 0 || quarter > 3 {
		return result, errors.New("invalid spatial model pose")
	}
	const p = lsystem.DefinitionPrecision53
	angle := float64(float32(float64(quarter) * math.Pi / 2))
	s, c := math.Sincos(angle)
	sn, cs := float32(s), float32(c)
	world := make([]lsystem.DefinitionTransform, len(m.nodes))
	bounds := make([]lsystem.SceneBound, len(m.nodes))
	var e error
	for i, n := range m.nodes {
		if n.parent < 0 {
			q := lsystem.DefinitionTransform{Rotation: [9]float32{cs, sn, 0, -sn, cs, 0, 0, 0, 1}, Scale: 1}
			rotated, err := lsystem.ComposeInstanceTransform(q, n.local, p)
			if err != nil {
				return result, err
			}
			world[i] = n.local
			world[i].Translation = point
			world[i].Rotation = rotated.Rotation
		} else {
			world[i], e = lsystem.ComposeSceneWorldTransform(world[n.parent], n.local, p)
			if e != nil {
				return result, e
			}
		}
		if n.data != nil {
			bounds[i], e = lsystem.TransformSceneBound(*n.data, world[i], p)
			if e != nil {
				return result, e
			}
		}
	}
	for i := len(m.nodes) - 1; i >= 0; i-- {
		for _, j := range m.nodes[i].children {
			incoming := bounds[j]
			if incoming.Radius == 0 {
				continue
			}
			if bounds[i].Radius == 0 {
				bounds[i] = incoming
				continue
			}
			bounds[i], e = lsystem.MergeSceneBounds(bounds[i], incoming, p)
			if e != nil {
				return result, e
			}
		}
		if m.nodes[i].billboard && len(m.nodes[i].children) != 0 {
			bounds[i], e = lsystem.BillboardSceneBound(bounds[i], world[i].Translation, p)
			if e != nil {
				return result, e
			}
		}
	}
	for i, n := range m.nodes {
		if n.cuts == 0 {
			continue
		}
		b := bounds[i]
		if b.Radius < 1 {
			b.Radius = 50
			b.Center = world[i].Translation
		}
		cut := lsystem.Circle{Center: [2]float32{b.Center[0], b.Center[1]}, Radius: b.Radius, Kind: 7}
		for range n.cuts {
			result.Circles = append(result.Circles, cut)
		}
	}
	result.Bound = bounds[0]
	return result, nil
}
