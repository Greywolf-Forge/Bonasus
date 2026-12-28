// SPDX-License-Identifier: MIT
package nap

import (
	"math"
	"slices"
)

type PickMesh struct {
	shapes []pickShape
}
type pickShape struct {
	vertices []NIFVec3
	indices  []uint16
	names    []string
	lo, hi   [3]float64
}

func (tree *ModelTree) SnapshotPick() *PickMesh {
	result := new(PickMesh)
	for _, part := range tree.Parts {
		for _, sh := range part.Pose.Shapes {
			if len(sh.Data.TriangleIndices) < 3 || len(sh.Positions) == 0 {
				continue
			}
			verts := slices.Clone(sh.Positions)
			r := pickShape{vertices: verts, indices: sh.Data.TriangleIndices, lo: point(verts[0]), hi: point(verts[0])}
			for _, p := range verts[1:] {
				v := point(p)
				for i := range v {
					r.lo[i] = min(r.lo[i], v[i])
					r.hi[i] = max(r.hi[i], v[i])
				}
			}
			pose, id := part.Pose, int(sh.Object)
			for id >= 0 {
				name := pose.rig.geometry.Walk.Records[id].Name
				if name != "" {
					r.names = append(r.names, name)
				}
				if link := pose.placement; link != nil && link.parent != nil && id == link.root {
					pose, id = link.parent, link.parentRoot
				} else {
					id = pose.rig.graph[id].parent
				}
			}
			result.shapes = append(result.shapes, r)
		}
	}
	return result
}

func (s *pickShape) within(origin, direction [3]float64, latest float64) bool {
	enter, leave := 0., latest
	for i, d := range direction {
		if d == 0 {
			if origin[i] < s.lo[i] || origin[i] > s.hi[i] {
				return false
			}
			continue
		}
		a, b := (s.lo[i]-origin[i])/d, (s.hi[i]-origin[i])/d
		enter, leave = max(enter, min(a, b)), min(leave, max(a, b))
		if enter > leave {
			return false
		}
	}
	return true
}

func pickSub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func pickCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func pickDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (m *PickMesh) Hit(origin, direction [3]float64) (names []string, depth float64, hit bool) {
	depth = math.Inf(1)
	for _, s := range m.shapes {
		if !s.within(origin, direction, depth) {
			continue
		}
		for i := 0; i+2 < len(s.indices); i += 3 {
			a := point(s.vertices[s.indices[i]])
			ab, ac := pickSub(point(s.vertices[s.indices[i+1]]), a), pickSub(point(s.vertices[s.indices[i+2]]), a)
			p := pickCross(direction, ac)
			det := pickDot(ab, p)
			if det <= 0 {
				continue
			}
			offset := pickSub(origin, a)
			u := pickDot(offset, p)
			if u < 0 || u > det {
				continue
			}
			q := pickCross(offset, ab)
			v := pickDot(direction, q)
			if v < 0 || u+v > det {
				continue
			}
			t := pickDot(ac, q) / det
			if t >= 0 && t < depth {
				names, depth, hit = s.names, t, true
			}
		}
	}
	return
}

func (m *PickMesh) HitWorld(actor ActorTransform, origin, direction [3]float32) []string {
	if actor.Scale == 0 {
		return nil
	}
	names, _, _ := m.Hit(point(actor.LocalPoint(origin)), point(actor.LocalVector(direction)))
	return names
}
