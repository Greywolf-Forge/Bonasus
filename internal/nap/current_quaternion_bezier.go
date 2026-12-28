// SPDX-License-Identifier: MIT
package nap

import "fmt"

func loadCurrentQuaternionBezierKeys(raw KFTrack) (KFTrack, error) {
	if err := validateCurrentQuaternionKeys(&raw); err != nil {
		return raw, err
	}
	loaded := raw
	loaded.Keys = append([]KFKey(nil), raw.Keys...)
	if len(loaded.Keys) < 2 {
		return loaded, nil
	}
	currentQuaternionPreprocessKeys(loaded.Keys)
	for index := range loaded.Keys {
		previous, next := index-1, index+1
		if previous < 0 {
			previous = index
		}
		if next == len(loaded.Keys) {
			next = index
		}
		control, err := currentQuaternionBezierControl(loaded.Keys[index].Value,
			loaded.Keys[previous].Value, loaded.Keys[next].Value)
		if err != nil {
			return loaded, fmt.Errorf("CURRENT Quaternion Bezier Fill key %d: %w", index, err)
		}

		loaded.Keys[index].Out = control
	}
	return loaded, nil
}

func currentQuaternionBezierControl(current, previous, next [4]float32) ([4]float32, error) {
	conjugate := currentQuaternionTCBConjugate(current)
	nextLog, err := currentQuaternionTCBLog(currentQuaternionTCBMul(conjugate, next))
	if err != nil {
		return [4]float32{}, err
	}
	previousLog, err := currentQuaternionTCBLog(currentQuaternionTCBMul(conjugate, previous))
	if err != nil {
		return [4]float32{}, err
	}
	tangent, err := currentQuaternionTCBExp(currentQuaternionTCBScale(
		currentQuaternionTCBAdd(nextLog, previousLog), -.25))
	if err != nil {
		return [4]float32{}, err
	}
	return currentQuaternionTCBMul(current, tangent), nil
}
