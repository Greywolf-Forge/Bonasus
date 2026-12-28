// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *CurrentActor) ActivateAdditionalSequence(id uint16, options CurrentActivation) (bool, error) {
	if a == nil {
		return false, errors.New("nil CURRENT actor")
	}
	if options.Transition {
		return false, unsupportedCurrent("CURRENT additional activation uses ordinary source ease phases")
	}
	sequence := a.loaded.get(id)
	if sequence == nil {
		return false, nil
	}
	if options.LinkedSequence != nil {
		if *options.LinkedSequence == CurrentNoSequence {
			options.LinkedSequence = nil
		} else if a.loaded.get(*options.LinkedSequence) == nil {
			return false, nil
		}
	}
	accepted, err := a.activateSequence(sequence, options)
	if err != nil || !accepted {
		return accepted, err
	}
	a.additionalSequences = append(a.additionalSequences, id)
	a.callbacksDirty = true
	return true, nil
}

func (a *CurrentActor) StopAdditionalSequence(id uint16, easeOut float32) (bool, error) {
	if a == nil {
		return false, errors.New("nil CURRENT actor")
	}
	sequence := a.loaded.get(id)
	if sequence == nil {
		return false, nil
	}
	if sequence.time.phase == 2 || sequence.time.phase == 3 {
		return false, nil
	}
	accepted, err := a.stopSequence(sequence, easeOut, false)
	if err != nil || !accepted {
		return accepted, err
	}
	for index, value := range a.additionalSequences {
		if value == id {
			last := len(a.additionalSequences) - 1
			a.additionalSequences[index] = a.additionalSequences[last]
			a.additionalSequences = a.additionalSequences[:last]
			break
		}
	}
	a.callbacksDirty = true
	return true, nil
}
func (a *CurrentActor) hasAdditionalSequence(id uint16) bool {
	for _, value := range a.additionalSequences {
		if value == id {
			return true
		}
	}
	return false
}
