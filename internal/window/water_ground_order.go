//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type currentWaterImageRange struct {
	diffuse, halfTiles, operations int
	groundOrder                    waterGroundOrder
}

type waterGroundOrder struct {
	ordinary    bool
	halfCount   int
	first, last int32
}

func (o *waterGroundOrder) reachHalf(class, feature, count int) error {
	if feature < 0 || int(int32(feature)) != feature || count <= 0 {
		return errors.New("Water HalfTile lacks a reached feature or shape")
	}
	key := presentation.EntitySpatialDrawKey(int32(class), int32(feature))
	if o.halfCount == 0 {
		o.first, o.last = key, key
	} else {
		o.first = min(o.first, key)
		o.last = max(o.last, key)
	}
	o.halfCount += count
	return nil
}

func (r currentWaterImageRange) groundPrefixKnown(image *presentation.WaterSelectionImage) bool {
	o := r.groundOrder
	if !o.ordinary || o.halfCount != r.halfTiles {
		return false
	}

	last := presentation.EntitySpatialDrawKey(landClass, landPriority)
	if r.halfTiles > 0 {
		if r.diffuse > 0 && o.first <= last {
			return false
		}
		last = o.last
	}
	if r.operations == 0 {
		return true
	}
	if len(image.Draws) == 0 {
		return false
	}
	for i, draw := range image.Draws {
		if !draw.SourceKeyKnown || draw.SourceKey <= last || i > 0 && draw.SourceKey < image.Draws[i-1].SourceKey {
			return false
		}
	}
	return true
}

func (packet *currentWaterRolePacket) includeWaterGround() error {
	if _, err := currentWaterDrawIndex(packet.publication, packet.selection); err != nil {
		return err
	}
	if len(packet.imageRanges) != len(packet.selection.Images) {
		return errors.New("Water ground lost its reached image ranges")
	}
	ground := len(packet.diffuse) != 0 || len(packet.halfTiles) != 0
	if ground && (packet.publication == nil || packet.selection != packet.publication.Refraction || packet.selection.Role != fxcontract.CaptureRefraction || packet.groundSubmitted) {
		return errors.New("Water landscape lost its single refraction submission")
	}
	for i, op := range packet.operations {
		if op.sourceCamera || op.clear || op.occurrence != uint64(i) {
			return errors.New("Water lost its ordered caster body")
		}
	}
	var ops []currentSourceNativeOperation
	if ground {
		ops = make([]currentSourceNativeOperation, 0, len(packet.operations)+2*len(packet.imageRanges))
	}
	diffuse, half, caster := 0, 0, 0
	for i, r := range packet.imageRanges {
		if r.diffuse < 0 || r.diffuse > len(packet.diffuse)-diffuse ||
			r.halfTiles < 0 || r.halfTiles > len(packet.halfTiles)-half ||
			r.operations < 0 || r.operations > len(packet.operations)-caster {
			return errors.New("Water image exceeds its actual ground or caster range")
		}
		mixed := (r.diffuse > 0 || r.halfTiles > 0) && (r.operations > 0 || r.diffuse > 0 && r.halfTiles > 0)
		if mixed && !r.groundPrefixKnown(&packet.selection.Images[i]) {
			return &nap.UnsupportedCurrent{Operation: "Water mixed refraction image lacks a strict ordinary ground prefix"}
		}
		if ground {
			for _, parts := range [][]currentSourceNativeInstance{packet.diffuse[diffuse : diffuse+r.diffuse], packet.halfTiles[half : half+r.halfTiles]} {
				if len(parts) > 0 {
					ops = append(ops, currentSourceNativeOperation{occurrence: uint64(len(ops)), instances: parts})
				}
			}
			for _, op := range packet.operations[caster : caster+r.operations] {
				op.occurrence = uint64(len(ops))
				ops = append(ops, op)
			}
		}
		diffuse, half, caster = diffuse+r.diffuse, half+r.halfTiles, caster+r.operations
	}
	if diffuse != len(packet.diffuse) || half != len(packet.halfTiles) || caster != len(packet.operations) {
		return errors.New("Water image ranges omit a ground or caster occurrence")
	}
	if ground {
		packet.operations = ops
		packet.groundSubmitted = true
	}
	return nil
}
