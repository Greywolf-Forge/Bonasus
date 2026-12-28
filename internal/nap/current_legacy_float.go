// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func currentLegacyFloatInput(record int32, data *KFRecord) (*currentFloatSource, error) {
	unset := float32(-math.MaxFloat32)
	if data == nil {
		return prepareCurrentFloat(record, unset, nil)
	}
	if data.Type != "NiFloatData" || data.Track == nil {
		return nil, errors.New("legacy Float controller does not select physical FloatData")
	}
	keys := data.Track
	if len(keys.Keys) == 0 {
		return prepareCurrentFloat(record, unset, nil)
	}
	if legacyConstantKeys(*keys, 1) {
		return prepareCurrentFloat(record, keys.Keys[0].Value[0], nil)
	}
	return prepareCurrentFloat(record, unset, keys)
}
