// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type meshBirthGeometry struct {
	world                 lsystem.DefinitionTransform
	currentWorld          func() (lsystem.DefinitionTransform, lsystem.DefinitionTransform, error)
	prepareSkin           func() error
	skinVertex            func(*volumeBirth, *graphicscrt.Cursor, *nap.NIFMeshEmitter, *[3]float32, *[3]float32) (bool, error)
	skinEdge              func(*volumeBirth, *graphicscrt.Cursor, *nap.NIFMeshEmitter, *[3]float32, *[3]float32) (bool, error)
	skinFace              func(*volumeBirth, *graphicscrt.Cursor, *nap.NIFMeshEmitter, *[3]float32, *[3]float32) (bool, error)
	vertices, normals     []nap.NIFVec3
	vertexCount           uint16
	triangleCount         uint16
	triangle              func(uint16) ([3]uint16, error)
	triBased, lines, skin bool
}

func newMeshNormalTable() [256]uint32 { return nap.NewCurrentNormalTable() }

func meshVector(v nap.NIFVec3) [3]float32 { return [3]float32{v.X, v.Y, v.Z} }

func meshNormalizeApprox(v [3]float32, table *[256]uint32) [3]float32 {
	return nap.CurrentNormalizeApprox(v, table)
}

func meshLength(v [3]float32) float64 {
	return pc24.Length3(v)
}

func meshNormalizeExact(v [3]float32) [3]float32 {
	v, _ = meshNormalizeExactWithLength(v)
	return v
}

func meshNormalizeExactWithLength(v [3]float32) ([3]float32, float64) {
	return pc24.Normalize3(v)
}

func meshAverage2(a, b [3]float32) (out [3]float32) {
	for index := range out {
		sum := pc24.Add(float64(b[index]), float64(a[index]))
		if index == 2 {
			sum = float64(float32(sum))
		}
		out[index] = float32(pc24.Mul(sum, .5))
	}
	return out
}

func meshAverage3(a, b, c [3]float32) (out [3]float32) {
	third := float64(math.Float32frombits(0x3eaaaaab))
	for index := range out {
		sum := pc24.Add(float64(b[index]), float64(a[index]))
		if index == 2 {
			sum = float64(float32(sum))
		}
		sum = pc24.Add(sum, float64(c[index]))
		if index == 0 {
			sum = float64(float32(sum))
		}
		out[index] = float32(pc24.Mul(sum, third))
	}
	return out
}

func (b *volumeBirth) meshDraw(c *graphicscrt.Cursor) uint32 {
	b.draws++
	return uint32(c.Draw())
}

func meshIndex(draw uint32, extent int32) int32 {
	return int32(pc24.Mul(pc24.Mul(float64(draw), float64(extent)), float64(math.Float32frombits(0x38000100))))
}

func meshVertex(values []nap.NIFVec3, index uint16, role string) ([3]float32, error) {
	if int(index) >= len(values) {
		return [3]float32{}, fmt.Errorf("mesh emitter %s read %d outside physical stream %d", role, index, len(values))
	}
	return meshVector(values[index]), nil
}

func (b *volumeBirth) meshPosition(c *graphicscrt.Cursor, p *nap.NIFMeshEmitter, count uint16, slot func(uint16) (*meshBirthGeometry, error), system lsystem.DefinitionTransform, position, velocity *[3]float32) error {
	if count == 0 {
		return nil
	}
	index := meshIndex(b.meshDraw(c), int32(count))
	if index == int32(count) {
		index--
	}
	if index < 0 || index >= int32(count) {
		return nil
	}
	geometry, err := slot(uint16(index))
	if err != nil || geometry == nil {
		return err
	}
	if geometry.skin {
		if geometry.prepareSkin != nil {
			if err := geometry.prepareSkin(); err != nil {
				return err
			}
		}
		leaf := geometry.skinVertex
		switch p.EmissionMode {
		case 1, 3:
			leaf = geometry.skinFace
		case 2, 4:
			leaf = geometry.skinEdge
		}
		if leaf == nil {
			return errors.New("mesh emitter needs the current physical Skin/Partition operator")
		}
		completed, err := leaf(b, c, p, position, velocity)
		if err != nil || !completed {
			return err
		}
	} else {
		mode := p.EmissionMode
		if mode == 1 || mode == 3 {
			if !geometry.triBased && !geometry.lines {
				return nil
			}
		} else if mode == 2 || mode == 4 {
			if !geometry.triBased && !geometry.lines {
				return nil
			}
		}
		if (mode == 1 || mode == 3) && geometry.triBased {
			if err = b.meshFace(c, p, geometry, position, velocity); err != nil {
				return err
			}
		} else if mode >= 1 && mode <= 4 {
			if err = b.meshEdge(c, p, geometry, position, velocity); err != nil {
				return err
			}
		} else {
			index := meshIndex(b.meshDraw(c), int32(geometry.vertexCount)-1)
			if len(geometry.vertices) == 0 {
				return nil
			}
			point, err := meshVertex(geometry.vertices, uint16(index), "position")
			if err != nil {
				return err
			}
			*position = point

			normal, err := meshVertex(geometry.normals, uint16(index), "normal")
			if err != nil {
				return err
			}
			if p.VelocityMode == 0 {
				length := meshLength(*velocity)
				for component := range velocity {
					velocity[component] = float32(pc24.Mul(float64(normal[component]), length))
				}
			}
		}
		if len(geometry.vertices) == 0 {
			return nil
		}
	}
	world := geometry.world
	if geometry.currentWorld != nil {
		world, system, err = geometry.currentWorld()
		if err != nil {
			return err
		}
	}
	if err := b.meshWorldVelocity(c, p, world, system, position, velocity); err != nil {
		return err
	}
	for component := range position {
		if !finiteBirth(position[component]) || !finiteBirth(velocity[component]) {
			return errors.New("mesh birth reached an unqualified nonfinite output")
		}
	}
	return nil
}

func (b *volumeBirth) meshTriangle(c *graphicscrt.Cursor, geometry *meshBirthGeometry) ([3]uint16, error) {
	count := int32(geometry.triangleCount)
	index := meshIndex(b.meshDraw(c), count)
	if index == count {
		index--
	}
	if index < 0 || geometry.triangle == nil {
		return [3]uint16{}, errors.New("mesh emitter triangle read outside physical topology")
	}
	var triangle [3]uint16
	for attempt := 0; attempt < 6; attempt++ {
		var err error
		triangle, err = geometry.triangle(uint16(index))
		if err != nil {
			return triangle, err
		}
		if triangle[0] != triangle[1] && triangle[0] != triangle[2] && triangle[1] != triangle[2] {
			break
		}
		index++
		if index >= count {
			index = 0
		}
	}
	return triangle, nil
}

func (b *volumeBirth) meshNormal(normal, incoming [3]float32) ([3]float32, error) {
	if b.process == nil {
		return incoming, errors.New("mesh emitter has no process normal table")
	}
	normal = meshNormalizeApprox(normal, &b.process.meshNormalTable)
	length := meshLength(incoming)
	for component := range normal {
		normal[component] = float32(pc24.Mul(float64(normal[component]), length))
	}
	return normal, nil
}

func (b *volumeBirth) meshFace(c *graphicscrt.Cursor, p *nap.NIFMeshEmitter, geometry *meshBirthGeometry, position, velocity *[3]float32) error {
	indices, err := b.meshTriangle(c, geometry)
	if err != nil || len(geometry.vertices) == 0 {
		return err
	}
	var vertices [3][3]float32
	for index, vertex := range indices {
		if vertices[index], err = meshVertex(geometry.vertices, vertex, "position"); err != nil {
			return err
		}
	}
	*position = meshAverage3(vertices[0], vertices[1], vertices[2])
	if p.VelocityMode == 0 && len(geometry.normals) != 0 {
		var normals [3][3]float32
		for index, vertex := range indices {
			if normals[index], err = meshVertex(geometry.normals, vertex, "normal"); err != nil {
				return err
			}
		}
		if *velocity, err = b.meshNormal(meshAverage3(normals[0], normals[1], normals[2]), *velocity); err != nil {
			return err
		}
	}
	if p.EmissionMode == 3 {
		var ab, ac [3]float32
		for index := range ab {
			ab[index] = float32(pc24.Sub(float64(vertices[1][index]), float64(vertices[0][index])))
			ac[index] = float32(pc24.Sub(float64(vertices[2][index]), float64(vertices[0][index])))
		}
		reciprocal := float64(math.Float32frombits(0x38000100))
		u := float32(pc24.Mul(float64(b.meshDraw(c)), reciprocal))
		for index := range ab {
			ab[index] = float32(pc24.Mul(float64(ab[index]), float64(u)))
		}
		v := pc24.Mul(pc24.Mul(float64(b.meshDraw(c)), pc24.Sub(1, float64(u))), reciprocal)
		for index := range position {
			acv := pc24.Mul(float64(ac[index]), v)
			abu := pc24.Add(float64(ab[index]), float64(vertices[0][index]))
			if index != 0 {
				acv, abu = float64(float32(acv)), float64(float32(abu))
			}
			position[index] = float32(pc24.Add(abu, acv))
		}
	}
	return nil
}

func (b *volumeBirth) meshEdge(c *graphicscrt.Cursor, p *nap.NIFMeshEmitter, geometry *meshBirthGeometry, position, velocity *[3]float32) error {
	var indices [2]uint16
	if geometry.triBased {
		triangle, err := b.meshTriangle(c, geometry)
		if err != nil {
			return err
		}
		switch b.meshDraw(c) % 3 {
		case 0:
			indices = [2]uint16{triangle[0], triangle[1]}
		case 1:
			indices = [2]uint16{triangle[1], triangle[2]}
		case 2:
			indices = [2]uint16{triangle[0], triangle[2]}
		}
	} else {
		index := meshIndex(b.meshDraw(c), int32(geometry.vertexCount)-1)
		indices = [2]uint16{uint16(index), uint16(index + 1)}
	}
	if len(geometry.vertices) == 0 {
		return nil
	}
	var vertices [2][3]float32
	for index, vertex := range indices {
		var err error
		if vertices[index], err = meshVertex(geometry.vertices, vertex, "position"); err != nil {
			return err
		}
	}
	*position = meshAverage2(vertices[0], vertices[1])
	if p.VelocityMode == 0 && len(geometry.normals) != 0 {
		var normals [2][3]float32
		var err error
		for index, vertex := range indices {
			if normals[index], err = meshVertex(geometry.normals, vertex, "normal"); err != nil {
				return err
			}
		}
		if *velocity, err = b.meshNormal(meshAverage2(normals[0], normals[1]), *velocity); err != nil {
			return err
		}
	}
	if p.EmissionMode == 4 {
		var delta [3]float32
		for index := range delta {
			delta[index] = float32(pc24.Sub(float64(vertices[1][index]), float64(vertices[0][index])))
		}
		factor := pc24.Mul(float64(b.meshDraw(c)), float64(math.Float32frombits(0x38000100)))
		for index := range position {
			scaled := pc24.Mul(float64(delta[index]), factor)
			if index != 0 {
				scaled = float64(float32(scaled))
			}
			position[index] = float32(pc24.Add(scaled, float64(vertices[0][index])))
		}
	}
	return nil
}

func (b *volumeBirth) meshWorldVelocity(c *graphicscrt.Cursor, p *nap.NIFMeshEmitter, mesh, system lsystem.DefinitionTransform, position, velocity *[3]float32) error {
	inverse, err := lsystem.InverseInstanceTransform(system, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	relative, err := lsystem.ComposeInstanceTransform(inverse, mesh, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	*position = lsystem.InstancePoint(relative, *position, lsystem.DefinitionPrecision24)
	speed := func() float64 {
		return pc24.Add(pc24.Mul(pc24.Sub(pc24.Mul(float64(b.meshDraw(c)), float64(math.Float32frombits(0x38000100))), .5), float64(p.SpeedVariation)), float64(p.Speed))
	}
	switch p.VelocityMode {
	case 0:
		*velocity = lsystem.RotateInstanceVector(relative.Rotation, *velocity, lsystem.DefinitionPrecision24)
	case 1:
		for index := range velocity {
			velocity[index] = float32(pc24.Sub(pc24.Mul(float64(b.meshDraw(c)), float64(math.Float32frombits(0x38800100))), 1))
		}
		*velocity = meshNormalizeExact(*velocity)
		scalar := speed()
		for index := range velocity {
			velocity[index] = float32(pc24.Mul(float64(velocity[index]), scalar))
		}
	case 2:
		direction := lsystem.RotateInstanceVector(relative.Rotation, meshVector(p.Direction), lsystem.DefinitionPrecision24)
		scalar := float32(speed())
		direction = meshNormalizeExact(direction)
		for index := range velocity {
			velocity[index] = float32(pc24.Mul(float64(direction[index]), float64(scalar)))
		}
	}
	return nil
}

func NormalizeEntityDirectionPC24(v [3]float32) ([3]float32, float64) {
	normalized, length := meshNormalizeExactWithLength(v)
	if math.IsNaN(length) {
		return [3]float32{}, 0
	}
	return normalized, length
}
