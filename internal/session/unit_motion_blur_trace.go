//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"os"
)

func (m *unitMotionBlur) traceSourceTexture(phase string, maskRequested bool, maskPath string, sourceNonNull bool, cause error) {
	if !traceUnitModelCall || m == nil || m.sub == nil || m.sub.owner == nil {
		return
	}
	sub, owner := m.sub, m.sub.owner
	o := struct {
		unitModelCallIdentity
		Phase         string
		IdentityKnown bool
		MaskRequested bool
		MaskPath      string
		SourceNonNull bool
		Error         string
	}{
		Phase: phase, MaskRequested: maskRequested, MaskPath: maskPath,
		SourceNonNull: sourceNonNull,
	}
	o.Incarnation, o.Serial, o.Generation, o.MemberOrdinal = owner.incarnation, owner.serial, owner.generation, sub.ordinal
	if owner.binding != nil && owner.binding.UnitBody != nil {
		o.Unit, o.IdentityKnown = owner.binding.UnitBody.Unit, true
	}
	if owner.host != nil && owner.host.unitFrame.activeFrame != nil {
		frame := owner.host.unitFrame.activeFrame
		o.FrameKnown, o.FrameIncarnation, o.FrameOrdinal = true, frame.Incarnation, frame.Ordinal
	}
	if cause != nil {
		o.Error = cause.Error()
	}
	if line, err := json.Marshal(o); err == nil {
		fmt.Fprintf(os.Stderr, "X5_UNIT_MOTION_BLUR_SOURCE %s\n", line)
	}
}
