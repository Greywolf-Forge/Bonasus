// SPDX-License-Identifier: MIT
package session

import "errors"

type unitNotifyObservation struct {
	Mission, Event int32
	Observed       bool
}

type unitNotifyDefaultCalls struct {
	NotifySub func(index int, event int32) (bool, error)
	Facing    func() (int32, error)
	Layout    func(event, facing int32) error
}

func runUnitNotify(mission int32, event func(int32) (int32, error), common unitNotifyDefaultCalls,
	special func(mission, event int32) error) (out unitNotifyObservation, err error) {
	if mission == -1 {
		return out, errors.New("Unit Notify requires the actual CURRENT resolution")
	}
	if event == nil {
		return out, errors.New("Unit Notify has no reached event lookup")
	}
	value, err := event(mission)
	if err != nil {
		return out, err
	}
	out = unitNotifyObservation{Mission: mission, Event: value, Observed: true}
	switch mission {
	case 7, 14:
		return out, nil
	case 37, 38, 44, 45, 46:
		if special == nil {
			return out, errors.New("Unit Notify has no reached specialized receiver")
		}
		return out, special(mission, value)
	default:
		if common.NotifySub == nil {
			return out, errors.New("Unit Notify has no reached ordered Sub owner")
		}
		for index := 0; ; index++ {
			more, err := common.NotifySub(index, value)
			if err != nil {
				return out, err
			}
			if !more {
				break
			}
		}
		if common.Facing == nil {
			return out, errors.New("Unit Notify has no reached facing query")
		}
		facing, err := common.Facing()
		if err != nil {
			return out, err
		}
		if common.Layout == nil {
			return out, errors.New("Unit Notify has no reached layout receiver")
		}
		return out, common.Layout(value, facing)
	}
}
