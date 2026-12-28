// SPDX-License-Identifier: MIT
package nap

import (
	"math"
	"reflect"
	"slices"
)

func reusableDrawMaps(p *NIFTexturingPropertyRaw) []NIFTextureDescriptorRaw {
	if p == nil {
		return nil
	}
	for i := range p.Textures {
		d := &p.Textures[i]
		if d.sourcePublicationErr != nil || d.knownSourceObservation != nil || d.renderedObservation != nil ||
			d.directObservation != nil || d.sourceObservation != nil && d.sourceObservation.pixels != nil {
			return nil
		}
	}
	return p.Textures
}

func snapshotDrawMaps(live, previous []NIFTextureDescriptorRaw, memo *currentSourceTextureMemo) ([]NIFTextureDescriptorRaw, error) {
	if len(live) == 0 {
		return slices.Clone(live), nil
	}
	shared := len(previous) == len(live)
	rows := previous
	if !shared {
		rows = make([]NIFTextureDescriptorRaw, len(live))
	}
	for i := range live {
		row := live[i]
		if i < len(previous) {
			memo.previousDraw = previous[i].sourceObservation
		}
		err := row.snapshotSourceTexture(memo)
		memo.previousDraw = nil
		if err != nil {
			return nil, err
		}
		if shared {
			if sameDrawMap(&row, &previous[i]) {
				continue
			}
			shared = false
			rows = make([]NIFTextureDescriptorRaw, len(live))
			copy(rows, previous[:i])
		}
		rows[i] = row
	}
	return rows, nil
}

func sameDrawSource(a, b *CurrentSourceTextureObservation) bool {

	if a.pixels != nil || b.pixels != nil || a.resident != nil && reflect.TypeOf(a.resident).Kind() != reflect.Pointer {
		return false
	}
	return *a == *b
}

func sameDrawMap(a, b *NIFTextureDescriptorRaw) bool {
	if a.sourcePublicationErr != nil || b.sourcePublicationErr != nil || *a != *b {
		return false
	}

	return drawTransformBits(&a.Transform) == drawTransformBits(&b.Transform)
}

func drawTransformBits(v *NIFTextureTransformRaw) (words [16]uint32) {
	words[0], words[1] = math.Float32bits(v.Offset.X), math.Float32bits(v.Offset.Y)
	words[2], words[3] = math.Float32bits(v.Scale.X), math.Float32bits(v.Scale.Y)
	words[4] = math.Float32bits(v.Rotation)
	words[5], words[6] = math.Float32bits(v.Origin.X), math.Float32bits(v.Origin.Y)
	for i, value := range v.current.matrix {
		words[7+i] = math.Float32bits(value)
	}
	return words
}
