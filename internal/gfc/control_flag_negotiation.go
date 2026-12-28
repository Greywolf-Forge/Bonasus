// SPDX-License-Identifier: MIT
package gfc

import "errors"

var ErrControlFlagNegotiationAdapter = errors.New("control flag negotiation requires the existing Control adapter")
var ErrControlFlagNegotiationInput = errors.New("control flag negotiation requires normalized requested secondary flags")

type ControlFlagWords struct {
	Primary, Secondary uint32
}

func (w ControlFlagWords) bits() uint64 { return uint64(w.Primary) | uint64(w.Secondary)<<32 }
func controlFlagWords(bits uint64) ControlFlagWords {
	return ControlFlagWords{Primary: uint32(bits), Secondary: uint32(bits >> 32)}
}

type ControlFlagNegotiationRequest struct {
	NewRequested, OldRequested, OldEffective ControlFlagWords
	Force                                    uint8
	InvalidateProperty                       uint16
}

type ControlFlagNegotiationResult struct {
	Effective ControlFlagWords
	Changes   uint32
	Completed bool
}

type ControlFlagNegotiationHost interface {
	Current(ActivityRef) (bool, error)
	HasControlManager(ActivityRef) (bool, error)
	ControlFlagPropertyID(property string) (uint16, error)
	QueryControlFlags(self ActivityRef, property uint16, output *ControlFlagWords) (bool, error)
}

var controlFlagNegotiationGroups = [...]struct {
	property       string
	mask, fallback uint64
}{
	{"GFC_Control_Flag_Transparent", 0x000000000c000000, 0x0000000008000000},
	{"GFC_Control_Flag_SolidInner", 0x0000000030000000, 0x0000000020000000},
	{"GFC_Control_Flag_SolidBackground", 0x00000000c0000000, 0x0000000080000000},
	{"GFC_Control_Flag_RegionClip", 0x0000300000000000, 0x0000200000000000},
	{"GFC_Control_Flag_RegionClipParent", 0x0000c00000000000, 0x0000800000000000},
	{"GFC_Control_Flag_NoExternalWindow", 0x00000c0000000000, 0x0000080000000000},
	{"GFC_Control_Flag_HitTest", 0x0000000000007000, 0x0000000000004000},
	{"GFC_Control_Flag_TopLayer", 0x0000000000300000, 0x0000000000200000},
	{"GFC_Control_Flag_TopLayerBitmap", 0x0000000000c00000, 0x0000000000800000},
	{"GFC_Control_Flag_BottomLayerBitmap", 0x0000000003000000, 0x0000000002000000},
}

func NegotiateControlFlags(host ControlFlagNegotiationHost, self ActivityRef, request ControlFlagNegotiationRequest) (result ControlFlagNegotiationResult, err error) {
	result.Effective = request.OldEffective
	if request.NewRequested.Secondary&0xff000000 != 0 {
		return result, ErrControlFlagNegotiationInput
	}
	if host == nil {
		return result, ErrControlFlagNegotiationAdapter
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	live, err := host.Current(self)
	if err != nil || !live {
		return result, err
	}

	query := func(property uint16) (output ControlFlagWords, accepted, live bool, err error) {
		live, err = host.Current(self)
		if err != nil || !live {
			return output, false, false, err
		}
		accepted, err = host.QueryControlFlags(self, property, &output)
		current, after := host.Current(self)
		err = errors.Join(err, after)
		return output, accepted, current && err == nil, err
	}
	oldEffective := request.OldEffective.bits()
	candidate := oldEffective
	if request.NewRequested != request.OldRequested || request.Force != 0 {
		candidate = request.NewRequested.bits()
		hasManager, e := host.HasControlManager(self)
		if e != nil {
			return result, e
		}
		if hasManager {
			for _, group := range controlFlagNegotiationGroups {
				if candidate&group.mask != 0 {
					continue
				}
				property, e := host.ControlFlagPropertyID(group.property)
				if e != nil {
					return result, e
				}
				output, _, live, e := query(property)
				if e != nil || !live {
					return result, e
				}
				candidate = candidate&^group.mask | output.bits()&group.mask
				if candidate&group.mask == 0 {
					candidate |= group.fallback & group.mask
				}
			}
		}
		const preserve uint64 = 0xff00000000000000
		candidate = candidate&^preserve | oldEffective&preserve
	}
	result.Effective = controlFlagWords(candidate)
	if candidate == oldEffective {
		result.Completed = true
		return result, nil
	}
	hasManager, err := host.HasControlManager(self)
	if err != nil {
		return result, err
	}
	if !hasManager {
		result.Completed = true
		return result, nil
	}
	output, accepted, live, err := query(request.InvalidateProperty)
	if err != nil || !live {
		return result, err
	}
	changeMask := uint64(0x1604000004100006)
	if accepted {
		changeMask = output.bits()
	}
	delta := candidate ^ oldEffective
	if delta&changeMask != 0 {
		result.Changes |= 1
	}
	if delta&0x0004000000000000 != 0 {
		result.Changes |= 2
	}
	if delta&0x010403000000000b != 0 {
		result.Changes |= 4
	}
	result.Completed = true
	return result, nil
}
