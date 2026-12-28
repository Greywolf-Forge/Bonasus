// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/pc24"
)

type citySpatialReadyCalls interface {
	revealed() (bool, error)
	horizontalExtent() (float32, error)
	visibilityAt(float32) (float64, error)
	detailMode() (uint32, error)
	globeF4() (byte, error)
	commonReady() (bool, error)
}

func evaluateCitySpatialReady(call citySpatialReadyCalls) (bool, error) {
	if call == nil {
		return false, errors.New("City v54 lacks its actual call receiver")
	}
	revealed, err := call.revealed()
	if err != nil || !revealed {
		return false, err
	}
	extent, err := call.horizontalExtent()
	if err != nil {
		return false, err
	}
	fader, err := call.visibilityAt(extent)
	if err != nil {
		return false, err
	}
	nonzero := fader != 0
	mode, err := call.detailMode()
	if err != nil {
		return false, err
	}
	if mode == 4 {
		value, err := call.globeF4()
		if err != nil || value == 0 {
			return false, err
		}
		if !nonzero {
			return false, nil
		}
		return call.commonReady()
	}
	mode, err = call.detailMode()
	if err != nil {
		return false, err
	}
	if mode == 8 {
		ready, err := call.commonReady()
		if err != nil || !ready {
			return false, err
		}
		return nonzero, nil
	}
	return call.commonReady()
}

func evaluateCitySpatialVisible(read128 func() (byte, error), readMask func() uint32) (bool, error) {
	if read128 == nil {
		return false, errors.New("City v9C lacks its physical Globe+128 read")
	}
	value, err := read128()
	if err != nil || value != 0 {
		return false, err
	}
	if readMask == nil {
		return false, errors.New("City v9C lacks its process render-mask owner")
	}
	mask := byte(readMask())
	return mask&0xC0 != 0 && mask&0x08 != 0, nil
}

func citySpatialHorizontalExtent(width uint32, spacing, plotSize float32) float32 {
	count := float64(int32(width))
	if int32(width) < 0 {
		count = pc24.Add(count, 4294967296)
	}
	count = pc24.Sub(count, 1)
	return float32(pc24.Sub(pc24.Mul(count, float64(spacing)), float64(plotSize)))
}
