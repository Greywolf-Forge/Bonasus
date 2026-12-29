// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"math"
)

type modelStream []byte

func (b *modelStream) words(v ...uint32) {
	for _, w := range v {
		*b = binary.LittleEndian.AppendUint32(*b, w)
	}
}

func (b *modelStream) shorts(v ...uint16) {
	for _, w := range v {
		*b = binary.LittleEndian.AppendUint16(*b, w)
	}
}

func (b *modelStream) floats(v ...float32) {
	for _, f := range v {
		b.words(math.Float32bits(f))
	}
}

func newModelStream(types []string, records ...uint16) modelStream {
	b := modelStream(nifHeaderPrefix + "20.0.0.4\n")
	b.words(0x14000004)
	b = append(b, 1)
	b.words(0, uint32(len(records)))
	b.shorts(uint16(len(types)))
	for _, kind := range types {
		b.words(uint32(len(kind)))
		b = append(b, kind...)
	}
	b.shorts(records...)
	b.words(0)
	return b
}

func (b *modelStream) anonymous() {
	b.words(0, 0, math.MaxUint32)
}

func (b *modelStream) object(scale float32, properties ...uint32) {
	b.anonymous()
	b.shorts(0x000c)
	b.floats(0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, scale)
	b.words(uint32(len(properties)))
	b.words(properties...)
	b.words(math.MaxUint32)
}

func emptyModelData() []byte {
	b := newModelStream([]string{"NiNode"}, 0)
	b.object(1)
	b.words(0, 0)
	b.words(1, 0)
	return b
}

func missingModelData() []byte {
	b := newModelStream([]string{"NiNode", "NiTriShape", "NiTriShapeData", "NiMaterialProperty", "NiVertexColorProperty"}, 0, 0, 1, 2, 3, 4)
	b.object(1)
	b.words(1, 1, 0)
	b.object(50)
	b.words(1, 2, 0)
	b.object(1, 4, 5)
	b.words(3, math.MaxUint32)
	b = append(b, 0)
	b.sphere()
	b.anonymous()
	b.floats(1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 0, 1)
	b.anonymous()
	b.shorts(0)
	b.words(0, 0)
	b.words(1, 0)
	return b
}

func (b *modelStream) sphere() {
	const columns, rings = 8, 5
	const north = 1 + columns*rings
	var vertices [north + 1][3]float32
	vertices[0][2], vertices[north][2] = -1, 1
	for r := range rings {
		z, radius := math.Sincos(math.Pi * (float64(r+1)/(rings+1) - 0.5))
		for c := range columns {
			y, x := math.Sincos(2 * math.Pi * float64(c) / columns)
			vertices[1+columns*r+c] = [3]float32{float32(x * radius), float32(y * radius), float32(z)}
		}
	}
	b.words(0)
	b.shorts(uint16(len(vertices)))
	*b = append(*b, 0x1f, 0, 1)
	for _, v := range vertices {
		b.floats(v[:]...)
	}
	b.shorts(0)
	*b = append(*b, 1)
	for _, v := range vertices {
		b.floats(v[:]...)
	}
	b.floats(0, 0, 0, 1)
	*b = append(*b, 0)
	b.shorts(0)
	b.words(math.MaxUint32)
	const triangles = 2 * columns * rings
	b.shorts(triangles)
	b.words(3 * triangles)
	*b = append(*b, 1)
	for c := range uint16(columns) {
		u, v := 1+c, 1+(c+1)%columns
		b.shorts(0, v, u)
		for range rings - 1 {
			b.shorts(u, v, v+columns, u, v+columns, u+columns)
			u, v = u+columns, v+columns
		}
		b.shorts(u, v, north)
	}
	b.shorts(0)
}
