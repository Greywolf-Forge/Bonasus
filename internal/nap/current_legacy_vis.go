// SPDX-License-Identifier: MIT
package nap

import "errors"

func currentLegacyVisInput(record int32, data *KFRecord) (*currentBoolSource, error) {
	input := &currentBoolSource{record: record, value: 2}
	if data == nil {
		return input, nil
	}
	if data.Type != "NiVisData" || data.Track == nil || !data.Track.ImplicitMode {
		return nil, errors.New("legacy KF head does not select implicit visibility data")
	}
	keys := *data.Track
	keys.Mode = 5
	if err := validateCurrentBoolKeys(&keys); err != nil {
		return nil, err
	}
	if len(keys.Keys) == 0 {
		return input, nil
	}
	keys.Keys = append([]KFKey(nil), keys.Keys...)
	for index := range keys.Keys {
		if keys.Keys[index].Value[0] != 0 {
			keys.Keys[index].Value[0] = 1
		}
	}
	if legacyConstantKeys(keys, 1) {
		input.value = byte(keys.Keys[0].Value[0])
	} else {
		input.keys = &keys
	}
	return input, nil
}
