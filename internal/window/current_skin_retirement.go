//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"slices"

	"bonasusx5/internal/nap"
)

func (p *GeometryResidency) RetireCurrentSkin(skin nap.CurrentSkinReference) error {
	if err := p.check(); err != nil {
		return err
	}
	return nap.RetireCurrentSkinRendererCache(skin)
}

func (p *GeometryResidency) RetireCurrentSkinPartition(partition nap.CurrentSkinPartitionReference) error {
	if err := p.check(); err != nil {
		return err
	}

	if err := partition.BeginRendererRetirement(); err != nil {
		return err
	}
	resources, err := partition.RendererRetirementResources()
	if err != nil {
		return err
	}
	warm := false
	for _, resource := range resources {
		warm = warm || resource != nil
	}
	if !warm {
		return nil
	}

	descriptors := make([]*residentUnitSkinPartition, len(resources))
	for index, resource := range resources {
		r, ok := resource.(*residentUnitSkinPartition)
		if !ok || r == nil || r.pool != p {
			return errors.New("warm Partition requires every actual descriptor in this renderer pool")
		}
		for _, prior := range descriptors[:index] {
			if prior == r {
				return errors.New("warm Partition aliases a descriptor across physical blocks")
			}
		}
		registered := 0
		for _, held := range p.unitSkinPartitions {
			if held == r {
				registered++
			}
		}
		if registered != 1 {
			return errors.New("warm Partition lost its exact pool registration")
		}
		descriptors[index] = r
	}
	for index, r := range descriptors {

		for at, held := range p.unitSkinPartitions {
			if held == r {
				p.unitSkinPartitions = slices.Delete(p.unitSkinPartitions, at, at+1)
				break
			}
		}
		r.close()
		if err := partition.ClearRendererResident(index, r); err != nil {
			return err
		}
	}

	return nil
}
