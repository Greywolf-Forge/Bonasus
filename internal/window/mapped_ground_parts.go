//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

func (region *groundRegion) groundParts() ([]spatialPart, *spatialPart, error) {
	if region == nil || region.plotPatch == nil {
		return nil, nil, errors.New("mapped ground lost its patch")
	}
	parts, n := region.ground.parts, len(region.grid)
	var water *spatialPart
	if region.water != nil {
		if len(parts)-n != 1 || parts[n].material != region.water {
			return nil, nil, errors.New("mapped Water differs from its single physical surface")
		}
		water = &parts[n]
	} else if len(parts) != n {
		return nil, nil, errors.New("mapped ground lost a diffuse batch or its Water owner")
	}
	for i := range parts {
		part := &parts[i]
		if part.node == nil || part.mesh == nil || part.material == nil {
			return nil, nil, errors.New("mapped ground lost a native part")
		}
		if water != nil && i < n && (part.material == water.material || part.mesh == water.mesh || part.node == water.node) {
			return nil, nil, errors.New("mapped diffuse batch aliases the Water surface")
		}
	}
	return parts[:n:n], water, nil
}

func (l *Land) bindGroundGrid(region *groundRegion, on bool) error {
	diffuse, _, err := region.groundParts()
	if err != nil {
		return err
	}
	for i := range diffuse {
		if err := l.bindSpatialGrid(&diffuse[i], region.grid[i], on); err != nil {
			return err
		}
	}
	return nil
}
