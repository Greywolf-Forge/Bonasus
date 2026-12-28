// SPDX-License-Identifier: MIT
package nap

import "slices"

func (r CurrentSkinPartitionReference) rendererRetirementResources() ([]GeometryResident, error) {
	if err := r.BeginRendererRetirement(); err != nil {
		return nil, err
	}
	p := r.state
	if p.blocksAllocated && p.blockCount == 0 {
		return nil, unsupportedCurrent("zero-cell Partition renderer first-cell observation is not qualified")
	}
	if p.resources == nil {
		return nil, unsupportedCurrent("Partition renderer retirement lacks its physical resource slots")
	}
	return p.resources.blocks, nil
}

func (r CurrentSkinPartitionReference) RendererRetirementResources() ([]GeometryResident, error) {
	resources, err := r.rendererRetirementResources()
	if err != nil {
		return nil, err
	}
	return slices.Clone(resources), nil
}

func (r CurrentSkinPartitionReference) ClearRendererResident(index int, resident GeometryResident) error {
	resources, err := r.rendererRetirementResources()
	if err != nil {
		return err
	}
	if resident == nil || index < 0 || index >= len(resources) || resources[index] != resident {
		return unsupportedCurrent("Partition renderer NULL store lost its exact retired descriptor")
	}
	resources[index] = nil
	return nil
}
