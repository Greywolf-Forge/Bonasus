// SPDX-License-Identifier: MIT
package nap

func (b CurrentSkinMeshBlock) TriangleCount() (uint16, error) {
	value, _, err := b.current()
	if err != nil {
		return 0, err
	}
	return value.NumTriangles, nil
}

func (b CurrentSkinMeshBlock) TriangleVertices(triangle int32) (out [3]uint16, err error) {
	value, owner, err := b.current()
	if err != nil {
		return out, err
	}
	at := int(triangle)
	if value.NumStrips == 0 {
		at *= 3
	}
	for corner := range out {
		if err := meshSkinBufferRead(owner, 4, at+corner, 2, len(owner.indices), "triangle index"); err != nil {
			return out, err
		}
		out[corner] = owner.indices[at+corner]
	}
	return out, nil
}
