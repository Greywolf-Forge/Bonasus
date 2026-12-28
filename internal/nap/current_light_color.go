// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func bindCurrentLightColor(records []NIFRecordRange, owner, id int32, version uint32) (*currentLightController, error) {
	source := &records[id]
	c := source.Clock
	if c == nil || c.Target != owner || c.Interpolator < -1 || int(c.Interpolator) >= len(records) {
		return nil, fmt.Errorf("invalid CURRENT LightColor #%d owner/input", id)
	}
	if recordLink(*source, "controller-data") >= 0 {
		return nil, unsupportedCurrent("CURRENT LightColor #%d requires legacy data operator", id)
	}
	if version != 0 && version < 0x0a01006d {
		return nil, unsupportedCurrent("CURRENT LightColor #%d requires legacy clock load", id)
	}
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return nil, errors.New("nonfinite CURRENT LightColor clock")
	}
	clock := *c

	clock.Flags |= 0x80
	out := &currentLightController{source: owner, channel: inlineChannel{controller: id, node: int(owner), property: -1, color: true, colorTarget: source.ColorTarget & 1, clock: clock},
		state: newInlineState(clock)}
	if c.Interpolator < 0 {
		return out, nil
	}
	if clock.Flags&0x20 != 0 {
		return nil, unsupportedCurrent("CURRENT LightColor #%d requires managed input producer", id)
	}
	input, err := bindCurrentPoint3(records, c.Interpolator)
	if err != nil {
		return nil, err
	}
	out.channel.pointInput = input
	return out, nil
}

func writeCurrentLightColor(target *CurrentLightState, selector uint16, value [3]float32) error {
	if target == nil {
		return errors.New("CURRENT LightColor has no physical target")
	}
	for i, v := range value {
		if !finite32(v) {
			return errors.New("nonfinite CURRENT LightColor")
		}
		if v < 0 {
			value[i] = 0
		} else if v > 1 {
			value[i] = 1
		}
	}
	if selector&1 != 0 {
		target.Revision++
		target.Value.Ambient.X = value[0]
		target.Value.Ambient.Y = value[1]
		target.Value.Ambient.Z = value[2]
		target.Value.Diffuse.X = 0
		target.Value.Diffuse.Y = 0
		target.Value.Diffuse.Z = 0
		target.Revision++
		target.Value.Specular.X = 0
		target.Value.Specular.Y = 0
		target.Value.Specular.Z = 0
		target.Revision++
	} else {
		target.Value.Ambient.X = 0
		target.Value.Ambient.Y = 0
		target.Revision += 3
		target.Value.Ambient.Z = 0
		target.Value.Diffuse.X = value[0]
		target.Value.Diffuse.Y = value[1]
		target.Value.Diffuse.Z = value[2]
		target.Value.Specular.X = value[0]
		target.Value.Specular.Y = value[1]
		target.Value.Specular.Z = value[2]
	}
	return nil
}
