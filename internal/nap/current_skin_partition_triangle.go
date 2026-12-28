// SPDX-License-Identifier: MIT
package nap

import "math"

type currentPartitionTriangleCell struct {
	next   *currentPartitionTriangleCell
	bone   uint32
	weight float32
}

type currentPartitionTriangleReduction struct {
	buckets  []*currentPartitionTriangleCell
	count    uint32
	affected []uint32

	chosenBone  uint32
	chosenKnown bool
}

func newCurrentPartitionTriangleReduction() *currentPartitionTriangleReduction {
	return &currentPartitionTriangleReduction{buckets: make([]*currentPartitionTriangleCell, 37)}
}

func (r *currentPartitionTriangleReduction) add(bone uint32, weight float32) {
	bucket := bone % uint32(len(r.buckets))
	for cell := r.buckets[bucket]; cell != nil; cell = cell.next {
		if cell.bone == bone {
			if cell.weight < weight {
				cell.bone, cell.weight = bone, weight
			}
			return
		}
	}
	cell := &currentPartitionTriangleCell{bone: bone, weight: weight}
	cell.next = r.buckets[bucket]
	r.buckets[bucket] = cell
	r.count++
}

func (r *currentPartitionTriangleReduction) clear() {
	for bucket := range r.buckets {
		for r.buckets[bucket] != nil {
			cell := r.buckets[bucket]
			r.buckets[bucket] = cell.next
			cell.weight = 0
			cell.bone, cell.next = 0, nil
		}
	}
	r.count = 0
}

func (b *currentSkinPartitionBuild) fillTriangleReduction(triangle [3]uint16) error {
	for _, vertex := range triangle {
		if int(vertex) >= len(b.influences) {
			return unsupportedCurrent("Partition triangle reached vertex %d outside GeometryData", vertex)
		}
		row := b.influences[vertex]
		count := len(row)
		for i := 0; i < count; i++ {
			b.triangleReduction.add(row[i].bone, row[i].weight)
		}
	}
	return nil
}

func (r *currentPartitionTriangleReduction) selectMinimum() error {
	seen := false
	minimum := math.Float32frombits(0x7f7fffff)
	for _, head := range r.buckets {
		for cell := head; cell != nil; cell = cell.next {
			seen = true
			if cell.weight < minimum {
				minimum = cell.weight
				r.chosenBone, r.chosenKnown = cell.bone, true
			}
		}
	}
	if !seen {
		return unsupportedCurrent("Partition triangle minimum reached a NULL map iterator")
	}
	return nil
}

func (r *currentPartitionTriangleReduction) appendAffected(vertex uint32) {
	if len(r.affected) == cap(r.affected) {
		capacity := max(1, cap(r.affected)*2)
		next := make([]uint32, len(r.affected), capacity)
		copy(next, r.affected)
		r.affected = next
	}
	r.affected = append(r.affected, vertex)
}

func currentPartitionSameBoneOrder(a, c []currentPartitionInfluence) bool {
	if len(a) != len(c) {
		return false
	}
	for i := range a {
		if a[i].bone != c[i].bone {
			return false
		}
	}
	return true
}

func (b *currentSkinPartitionBuild) triangleAffected(data *CurrentGeometryData, vertex uint16) error {
	r := b.triangleReduction
	r.affected = r.affected[:0]
	r.appendAffected(uint32(vertex))
	if int(vertex) >= len(b.influences) {
		return unsupportedCurrent("Partition affected row %d is outside transposed storage", vertex)
	}
	if int(vertex) >= len(b.inverse) {
		return unsupportedCurrent("Partition affected inverse read %d is outside allocation", vertex)
	}
	rank := int(b.inverse[vertex])
	visit := func(at int) (bool, error) {
		if at < 0 || at >= len(b.sorted) {
			return false, unsupportedCurrent("Partition affected sorted read %d is outside allocation", at)
		}
		candidate := b.sorted[at]
		order, err := currentPartitionVertexCompare(data, candidate, vertex)
		if err != nil || order != 0 {
			return false, err
		}
		if int(candidate) >= len(b.influences) {
			return false, unsupportedCurrent("Partition affected row %d is outside transposed storage", candidate)
		}
		if currentPartitionSameBoneOrder(b.influences[vertex], b.influences[candidate]) {
			r.appendAffected(uint32(candidate))
		}
		return true, nil
	}
	for at := rank - 1; at >= 0; at-- {
		equal, err := visit(at)
		if err != nil {
			return err
		}
		if !equal {
			break
		}
	}
	for at := rank + 1; at < len(b.inverse); at++ {
		equal, err := visit(at)
		if err != nil {
			return err
		}
		if !equal {
			break
		}
	}
	return nil
}

func currentPartitionRemoveFirst(row *[]currentPartitionInfluence, bone uint32) (bool, error) {
	values := *row
	for found := 0; found < len(values); found++ {
		if values[found].bone != bone {
			continue
		}
		if len(values) > 65536 {
			return false, unsupportedCurrent("Partition remove-first reached nonterminating WORD shift with count %d", len(values))
		}
		cursor := uint32(found)
		for at := int(uint16(cursor)); at < len(*row)-1; at = int(uint16(cursor)) {
			values[at].bone = values[at+1].bone
			values[at].weight = values[at+1].weight
			cursor++
		}
		*row = values[:len(*row)-1]
		return true, nil
	}
	return false, nil
}

func (b *currentSkinPartitionBuild) reduceTriangleInfluences(data *CurrentGeometryData, maxBones uint8) (bool, error) {
	r := b.triangleReduction
	triangleCount := int(data.value.TriangleCount)
	for index := 0; index < triangleCount; index++ {
		triangle, err := b.triangle(data, index)
		if err != nil {
			return false, err
		}
		if currentPartitionDegenerate(triangle) {
			continue
		}
		if err := b.fillTriangleReduction(triangle); err != nil {
			return false, err
		}
		remaining := r.count
		for remaining > uint32(maxBones) {
			if err := r.selectMinimum(); err != nil {
				return false, err
			}
			for _, vertex := range triangle {
				if err := b.triangleAffected(data, vertex); err != nil {
					return false, err
				}
				if !r.chosenKnown {
					return false, unsupportedCurrent("Partition triangle reached uninitialized selected bone")
				}
				for _, affected := range r.affected {
					removed, err := currentPartitionRemoveFirst(&b.influences[affected], r.chosenBone)
					if err != nil {
						return false, err
					}
					if !removed {
						continue
					}
					if len(b.influences[affected]) == 0 {
						return false, nil
					}
					currentNormalizePartitionInfluences(b.influences[affected])
				}
			}
			remaining--
			if remaining == uint32(maxBones) {
				break
			}
			r.clear()
			if err := b.fillTriangleReduction(triangle); err != nil {
				return false, err
			}
		}
		r.clear()
	}
	return true, nil
}

func (b *currentSkinPartitionBuild) freeReductionTemporaries() {
	b.sorted = nil
	b.inverse = nil
	if r := b.triangleReduction; r != nil {
		r.affected = nil
		r.clear()
		r.clear()
		r.buckets = nil
		b.triangleReduction = nil
	}
}

func (b *currentSkinPartitionBuild) freeTransposedInfluences() {
	for i := len(b.influences) - 1; i >= 0; i-- {
		b.influences[i] = nil
	}
	b.influences = nil
}
