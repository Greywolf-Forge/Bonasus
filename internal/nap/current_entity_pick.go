// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type CurrentEntityPickRay struct{ Origin, Direction [3]float32 }

func currentEntityPickFinite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}
func (r CurrentEntityPickRay) validate() error {
	for _, point := range [][3]float32{r.Origin, r.Direction} {
		for _, value := range point {
			if !currentEntityPickFinite(value) {
				return errors.New("CURRENT entity pick has a nonfinite source ray")
			}
		}
	}
	return nil
}

func currentEntityPickSphere(bound lsystem.SceneBound, ray CurrentEntityPickRay) (bool, error) {
	if !currentEntityPickFinite(bound.Radius) || bound.Radius < 0 {
		return false, errors.New("CURRENT entity pick has an invalid stored bound")
	}
	var d [3]float64
	for axis := range d {
		if !currentEntityPickFinite(bound.Center[axis]) {
			return false, errors.New("CURRENT entity pick has an invalid stored bound center")
		}
		d[axis] = pc24.Sub(float64(ray.Origin[axis]), float64(bound.Center[axis]))
	}
	squared := pc24.Add(pc24.Add(pc24.Mul(d[2], d[2]), pc24.Mul(d[1], d[1])), pc24.Mul(d[0], d[0]))
	outside := pc24.Sub(squared, pc24.Mul(float64(bound.Radius), float64(bound.Radius)))
	if outside <= 0 {
		return true, nil
	}
	along := pc24.Add(pc24.Add(pc24.Mul(d[2], float64(ray.Direction[2])), pc24.Mul(d[1], float64(ray.Direction[1]))), pc24.Mul(d[0], float64(ray.Direction[0])))
	if along >= 0 {
		return false, nil
	}
	length := pc24.Add(pc24.Add(pc24.Mul(float64(ray.Direction[1]), float64(ray.Direction[1])), pc24.Mul(float64(ray.Direction[2]), float64(ray.Direction[2]))), pc24.Mul(float64(ray.Direction[0]), float64(ray.Direction[0])))
	return pc24.Mul(length, float64(float32(outside))) <= pc24.Mul(along, along), nil
}

func (s *CurrentTree) entityPickNode(object int) (*plotCurrentAV, error) {
	if !s.valid(object) {
		return nil, errors.New("CURRENT entity pick reached an invalid physical AV")
	}
	n := s.nodes[object]
	if n.replaced || n.record == nil || n.effectLifetime != nil && n.effectLifetime.terminal {
		return nil, unsupportedCurrent("CURRENT entity pick reached a replaced or unfinished terminal AV")
	}
	return n, nil
}

func (s *CurrentTree) entityPickWalk(root int, ray CurrentEntityPickRay, observeHidden bool, geometry func(int, *plotCurrentAV) error) error {
	if err := ray.validate(); err != nil {
		return err
	}
	active := make(map[int]bool)
	var walk func(int) error
	walk = func(object int) error {
		if active[object] {
			return errors.New("CURRENT entity pick reached cyclic child ownership")
		}
		n, err := s.entityPickNode(object)
		if err != nil {
			return err
		}
		if observeHidden && n.flags&1 != 0 {
			return nil
		}
		inside, err := currentEntityPickSphere(n.bound, ray)
		if err != nil || !inside {
			return err
		}
		active[object] = true
		defer delete(active, object)
		if n.switchState != nil {
			if n.record.Type != "NiSwitchNode" || n.origin != nil {
				return unsupportedCurrent("entity selection requires a new switch node")
			}

			if child := n.selectedChild(); child >= 0 {
				return walk(child)
			}
			return nil
		}
		if currentPlainNodeBody(n.record.Type) || n.record.Type == "NiBillboardNode" {
			if !n.childStorageKnown || len(n.children) > int(n.childCapacity) {
				return unsupportedCurrent("entity pick Node has no physical child array")
			}
			for slot := 0; slot < len(n.children); slot++ {
				if child := n.children[slot]; child >= 0 {
					if err := walk(child); err != nil {
						return err
					}
				}
			}
			return nil
		}
		switch n.record.Type {
		case "NiTriShape", "NiTriStrips":
			return geometry(object, n)
		case "NiParticleSystem", "NiParticles", "NiTextureEffect":
			if observeHidden {
				return nil
			}
		}
		return unsupportedCurrent("entity pick reached unqualified leaf RTTI %s", n.record.Type)
	}
	return walk(root)
}

func (s *CurrentTree) PickEntityPrimaryBounds(root int, ray CurrentEntityPickRay) (hit bool, err error) {
	err = s.entityPickWalk(root, ray, true, func(int, *plotCurrentAV) error { hit = true; return nil })
	return hit, err
}

func (s *CurrentTree) EntityPickRootDistance(root int, ray CurrentEntityPickRay) (float32, error) {
	if err := ray.validate(); err != nil {
		return 0, err
	}
	node, err := s.entityPickNode(root)
	if err != nil {
		return 0, err
	}
	local := node.local.Translation
	var d [3]float64
	for axis := range d {
		d[axis] = pc24.Sub(float64(local[axis]), float64(ray.Origin[axis]))
	}
	yz := pc24.Add(pc24.Mul(d[1], float64(ray.Direction[1])), pc24.Mul(d[2], float64(ray.Direction[2])))
	distance := float32(pc24.Add(yz, pc24.Mul(d[0], float64(ray.Direction[0]))))
	if !currentEntityPickFinite(distance) {
		return distance, errors.New("CURRENT entity pick has a nonfinite root selection distance")
	}
	return distance, nil
}

func (s *CurrentTree) PickEntityRootBounds(root int, ray CurrentEntityPickRay) (distance float32, hit bool, err error) {
	hit, err = s.PickEntityPrimaryBounds(root, ray)
	if err != nil || !hit {
		return 0, hit, err
	}
	distance, err = s.EntityPickRootDistance(root, ray)
	return distance, hit, err
}

func currentEntityPickInverse(world lsystem.DefinitionTransform, value [3]float32, point bool) ([3]float32, error) {
	if !currentEntityPickFinite(world.Scale) || world.Scale == 0 {
		return [3]float32{}, errors.New("CURRENT entity secondary pick has a singular stored World")
	}
	translated := value
	if point {
		for axis := range translated {
			translated[axis] = float32(pc24.Sub(float64(value[axis]), float64(world.Translation[axis])))
		}
	}
	inverse := float32(pc24.Div(1, float64(world.Scale)))
	var out [3]float32
	for column := range out {
		rotation := float32(pc24.Add(pc24.Add(pc24.Mul(float64(world.Rotation[column]), float64(translated[0])), pc24.Mul(float64(world.Rotation[3+column]), float64(translated[1]))), pc24.Mul(float64(world.Rotation[6+column]), float64(translated[2]))))
		out[column] = float32(pc24.Mul(float64(rotation), float64(inverse)))
		if !currentEntityPickFinite(out[column]) {
			return out, errors.New("CURRENT entity secondary pick produced an invalid inverse ray")
		}
	}
	return out, nil
}

func currentEntityPickTriangle(ray CurrentEntityPickRay, a, b, c NIFVec3) (float32, bool) {
	av, bv, cv := [3]float32{a.X, a.Y, a.Z}, [3]float32{b.X, b.Y, b.Z}, [3]float32{c.X, c.Y, c.Z}
	var e1, e2 [3]float64
	for axis := range e1 {
		e1[axis] = float64(float32(pc24.Sub(float64(bv[axis]), float64(av[axis]))))
		e2[axis] = float64(float32(pc24.Sub(float64(cv[axis]), float64(av[axis]))))
	}
	d := [3]float64{float64(ray.Direction[0]), float64(ray.Direction[1]), float64(ray.Direction[2])}
	px := float64(float32(pc24.Sub(pc24.Mul(e2[2], d[1]), pc24.Mul(e2[1], d[2]))))
	py := float64(float32(pc24.Sub(pc24.Mul(e2[0], d[2]), pc24.Mul(e2[2], d[0]))))
	pzLive := pc24.Sub(pc24.Mul(e2[1], d[0]), pc24.Mul(e2[0], d[1]))
	pz := float64(float32(pzLive))
	det := pc24.Add(pc24.Add(pc24.Mul(pzLive, e1[2]), pc24.Mul(px, e1[0])), pc24.Mul(py, e1[1]))
	det32 := float64(float32(det))
	if !(det >= float64(math.Float32frombits(0x3727c5ac))) {
		return 0, false
	}
	tx := float64(float32(pc24.Sub(float64(ray.Origin[0]), float64(av[0]))))
	ty := float64(float32(pc24.Sub(float64(ray.Origin[1]), float64(av[1]))))
	tzLive := pc24.Sub(float64(ray.Origin[2]), float64(av[2]))
	tz := float64(float32(tzLive))
	u := pc24.Add(pc24.Add(pc24.Mul(tzLive, pz), pc24.Mul(ty, py)), pc24.Mul(tx, px))
	u32 := float64(float32(u))
	if u < 0 || u > det32 {
		return 0, false
	}
	qx := float64(float32(pc24.Sub(pc24.Mul(ty, e1[2]), pc24.Mul(tz, e1[1]))))
	qy := float64(float32(pc24.Sub(pc24.Mul(tz, e1[0]), pc24.Mul(e1[2], tx))))
	qzLive := pc24.Sub(pc24.Mul(tx, e1[1]), pc24.Mul(ty, e1[0]))
	qz := float64(float32(qzLive))
	v := pc24.Add(pc24.Add(pc24.Mul(qzLive, d[2]), pc24.Mul(qy, d[1])), pc24.Mul(qx, d[0]))
	v32 := float64(float32(v))
	if v < 0 || pc24.Add(v, u32) > det32 {
		return 0, false
	}
	distance := pc24.Add(pc24.Add(pc24.Mul(qz, e2[2]), pc24.Mul(qy, e2[1])), pc24.Mul(qx, e2[0]))
	distance32 := float64(float32(distance))
	if distance < 0 {
		return 0, false
	}
	inverse := pc24.Div(1, det32)
	_ = float32(pc24.Mul(inverse, u32))
	_ = float32(pc24.Mul(inverse, v32))
	return float32(pc24.Mul(inverse, distance32)), true
}

func (s *CurrentTree) PickEntitySecondary(root int, ray CurrentEntityPickRay) (hit bool, err error) {
	err = s.entityPickWalk(root, ray, false, func(object int, n *plotCurrentAV) error {
		origin, e := currentEntityPickInverse(n.world, ray.Origin, true)
		if e != nil {
			return e
		}
		direction, e := currentEntityPickInverse(n.world, ray.Direction, false)
		if e != nil {
			return e
		}
		data, e := s.GeometryData(object)
		if e != nil {
			return e
		}
		if data.value == nil || data.allocation == nil || data.current != nil && data.current.terminal {
			return unsupportedCurrent("entity secondary pick lacks live actual Data")
		}
		value := data.Value()
		if !value.HasVertices || len(value.Vertices) != int(value.VertexCount) || len(value.Vertices) < 3 {
			return unsupportedCurrent("entity secondary pick has no complete physical CPU vertex array")
		}
		for _, v := range value.Vertices {
			if !currentEntityPickFinite(v.X) || !currentEntityPickFinite(v.Y) || !currentEntityPickFinite(v.Z) {
				return errors.New("entity secondary pick has nonfinite actual vertices")
			}
		}
		triangles := value.TriangleIndices
		if n.record.Type == "NiTriStrips" {
			strips := value.SourceStrips
			if strips == nil || len(strips.Lengths) != len(strips.Strips) {
				return unsupportedCurrent("entity secondary pick lacks actual strip pointers/counts")
			}
			triangles = nil
			for slot, strip := range strips.Strips {
				if len(strip) != int(strips.Lengths[slot]) {
					return unsupportedCurrent("entity secondary strip count differs from its actual pointer")
				}
				for i := 2; i < len(strip); i++ {
					a, b, c := strip[i-2], strip[i-1], strip[i]
					if i&1 != 0 {
						a, b = b, a
					}
					if a != b && b != c && a != c {
						triangles = append(triangles, a, b, c)
					}
				}
			}
		} else if !value.HasTriangles || len(triangles) != int(value.TriangleCount)*3 {
			return unsupportedCurrent("entity secondary pick lacks its physical triangle pointer/count")
		}
		if len(triangles) == 0 || len(triangles)%3 != 0 {
			return unsupportedCurrent("entity secondary pick has no qualified physical triangles")
		}
		for _, index := range triangles {
			if int(index) >= len(value.Vertices) {
				return errors.New("entity secondary pick index exceeds actual vertices")
			}
		}
		local := CurrentEntityPickRay{Origin: origin, Direction: direction}
		for i := 0; i < len(triangles); i += 3 {
			distance, found := currentEntityPickTriangle(local, value.Vertices[triangles[i]], value.Vertices[triangles[i+1]], value.Vertices[triangles[i+2]])
			if found {
				if !currentEntityPickFinite(distance) {
					return errors.New("entity secondary pick stored a nonfinite hit distance")
				}
				hit = true
			}
		}
		return nil
	})
	return hit, err
}

func (s *CurrentTree) UpdateEntityPickRootBound(root int) error {
	n, err := s.entityPickNode(root)
	if err != nil {
		return err
	}
	if n.effectSnapshot || n.effectLifetime == nil {
		return unsupportedCurrent("entity pick root bound requires its live AV owner")
	}
	if n.switchState != nil {
		if n.record.Type != "NiSwitchNode" || n.origin != nil {
			return unsupportedCurrent("entity bounds require a new switch wrapper")
		}
		if n.switchState.flags&1 != 0 {
			selected := n.switchState.selected
			if selected < 0 {
				n.bound.Radius = 0
				return nil
			}
			if selected >= len(n.children) {
				return unsupportedCurrent("entity root bound selected slot exceeds physical extent")
			}
			child := n.children[selected]
			if child < 0 {
				n.bound.Radius = 0
				return nil
			}
			actual, e := s.entityPickNode(child)
			if e != nil {
				return e
			}
			n.bound = actual.bound
			return nil
		}
	} else if n.record.Type == "NiBillboardNode" {

		if n.childCount != 0 {
			bound, e := lsystem.BillboardSceneBound(n.bound, n.world.Translation, lsystem.DefinitionPrecision24)
			if e != nil {
				return e
			}
			n.bound = bound
		}
		return nil
	} else if !currentPlainNodeBody(n.record.Type) {
		if n.record.Type != "NiTriShape" && n.record.Type != "NiTriStrips" {
			return unsupportedCurrent("entity root-v6C has unqualified RTTI %s", n.record.Type)
		}
		data, e := s.GeometryData(root)
		if e != nil {
			return e
		}
		if data.current != nil && data.current.terminal {
			return unsupportedCurrent("entity root bound reached terminal Data")
		}
		if n.skin != nil {
			bound, e := n.skinBound(s)
			if e == nil {
				n.bound = bound
			}
			return e
		}
		local, e := data.Bound()
		if e != nil {
			return e
		}
		bound, e := lsystem.TransformSceneBound(lsystem.SceneBound{Center: [3]float32{local.Center.X, local.Center.Y, local.Center.Z}, Radius: local.Radius}, n.world, lsystem.DefinitionPrecision24)
		if e == nil {
			n.bound = bound
		}
		return e
	}
	if !n.childStorageKnown || len(n.children) > int(n.childCapacity) {
		return unsupportedCurrent("entity root bound lacks its actual child array")
	}
	n.bound.Radius = 0
	for _, child := range n.children {
		if child < 0 {
			continue
		}
		actual, e := s.entityPickNode(child)
		if e != nil {
			return e
		}
		if actual.bound.Radius != 0 {
			if n.bound.Radius == 0 {
				n.bound = actual.bound
			} else {
				bound, e := lsystem.MergeSceneBounds(n.bound, actual.bound, lsystem.DefinitionPrecision24)
				if e != nil {
					return e
				}
				n.bound = bound
			}
		}
	}
	return nil
}
