// SPDX-License-Identifier: MIT
package nap

import "slices"

func (d *CurrentGeometryData) removeLegacyParticleData(index uint16) error {
	if _, err := legacyParticleDataReceiver(d); err != nil {
		return err
	}
	if !d.snapshot && d.current.kind == "NiParticleMeshesData" {
		return d.removeLegacyParticleMeshData(index)
	}
	return d.removeLegacyParticleDataBase(index)
}

func (d *CurrentGeometryData) removeLegacyParticleDataBase(index uint16) error {
	p, err := legacyParticleDataReceiver(d)
	if err != nil {
		return err
	}
	last := p.active - 1
	if index == last {
		p.active--
		return nil
	}
	src, dst := int(last), int(index)
	v := d.value
	if v.Vertices == nil || src >= len(v.Vertices) || dst >= len(v.Vertices) ||
		src >= int(v.VertexCount) || dst >= int(v.VertexCount) {
		return unsupportedCurrent("legacy particle update: vertex array is missing")
	}
	if err := d.writeVertices(func(a []NIFVec3) error {
		a[dst].X, a[dst].Y, a[dst].Z = a[src].X, a[src].Y, a[src].Z
		return nil
	}); err != nil {
		return err
	}
	if v.VertexColors != nil {
		if src >= len(v.VertexColors) || dst >= len(v.VertexColors) {
			return unsupportedCurrent("legacy particle update: color array is missing")
		}

		if !d.private && d.modified&currentGeometryColors == 0 {
			v.VertexColors = slices.Clone(v.VertexColors)
		}
		d.modified |= currentGeometryColors
		v.VertexColors[dst] = v.VertexColors[src]
	}
	if v.Normals != nil {
		if src >= len(v.Normals) || dst >= len(v.Normals) {
			return unsupportedCurrent("legacy particle update: normal array is missing")
		}
		if err := d.writeNormals(func(a []NIFVec3) error {
			a[dst].X, a[dst].Y, a[dst].Z = a[src].X, a[src].Y, a[src].Z
			return nil
		}); err != nil {
			return err
		}
	}
	if p.arrays.Radii != nil {
		if !p.radiiKnown || src >= len(p.arrays.Radii) || dst >= len(p.arrays.Radii) {
			return unsupportedCurrent("legacy particle update: radius is unknown")
		}
		p.arrays.Radii[dst] = p.arrays.Radii[src]
	}
	if p.arrays.Sizes != nil {
		if src >= len(p.arrays.Sizes) || dst >= len(p.arrays.Sizes) || (src+1)*4 > p.sizesReadBytes {
			return unsupportedCurrent("legacy particle update: size is unknown")
		}
		p.arrays.Sizes[dst] = p.arrays.Sizes[src]
	}
	if p.arrays.Rotations != nil {
		for component := 0; component < 4; component++ {
			if src >= len(p.arrays.Rotations) || dst >= len(p.arrays.Rotations) || src*4+component >= p.rotationWords {
				return unsupportedCurrent("legacy particle update: quaternion component is unknown")
			}
			p.arrays.Rotations[dst][component] = p.arrays.Rotations[src][component]
		}
	}
	if p.arrays.Angles != nil {
		if src >= len(p.arrays.Angles) || dst >= len(p.arrays.Angles) {
			return unsupportedCurrent("legacy particle update: angle is missing")
		}
		p.arrays.Angles[dst] = p.arrays.Angles[src]
	}
	if p.arrays.Axes != nil {
		if src >= len(p.arrays.Axes) || dst >= len(p.arrays.Axes) {
			return unsupportedCurrent("legacy particle update: axis is missing")
		}
		p.arrays.Axes[dst] = p.arrays.Axes[src]
	}
	p.active--
	return nil
}
