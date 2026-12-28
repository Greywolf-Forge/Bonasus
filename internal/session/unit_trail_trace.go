//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

func (t *unitTrail) trace(stage string) {
	if !traceUnitModelCall || t == nil || t.sub == nil || t.sub.owner == nil {
		return
	}
	sub, runtime := t.sub, t.sub.owner
	o := struct {
		unitModelCallIdentity
		Stage                                      string
		IdentityKnown                              bool
		TexturePath                                string
		Node, Shape                                int
		NodeReferences, ShapeReferences            uint32
		NodeReferencesKnown, ShapeReferencesKnown  bool
		ParametersKnown                            bool
		WidthBits, LengthBits, TaperBits, TimeBits uint32
		HistoryCount                               int
		ConstructionPending, Retired               bool
		Error, ObservationError                    string
	}{Stage: stage, TexturePath: t.texturePath, Node: -1, Shape: -1, ConstructionPending: t.construction != nil, Retired: t.retired}
	o.Incarnation, o.Serial, o.Generation, o.MemberOrdinal = runtime.incarnation, runtime.serial, runtime.generation, sub.ordinal
	if runtime.binding != nil && runtime.binding.UnitBody != nil {
		o.Unit = runtime.binding.UnitBody.Unit
		o.IdentityKnown = true
	}
	if runtime.host != nil && runtime.host.unitFrame.activeFrame != nil {
		frame := runtime.host.unitFrame.activeFrame
		o.FrameKnown, o.FrameIncarnation, o.FrameOrdinal = true, frame.Incarnation, frame.Ordinal
	}
	if t.history != nil {
		h := t.history
		o.ParametersKnown = true
		o.WidthBits, o.LengthBits, o.TaperBits, o.TimeBits = math.Float32bits(h.width), math.Float32bits(h.length), math.Float32bits(h.taper), math.Float32bits(h.time)
		o.HistoryCount = len(h.points)
	}
	if sub.failed != nil {
		o.Error = sub.failed.Error()
	}
	if ref := t.node.Borrow(); !ref.IsNull() {
		_, object, err := ref.Resolve()
		if err == nil {
			o.Node = object
			o.NodeReferences, err = ref.ReferenceCount()
			o.NodeReferencesKnown = err == nil
		}
		if err != nil {
			o.ObservationError = err.Error()
		}
	}
	if ref := t.shape.Borrow(); !ref.IsNull() {
		_, object, err := ref.Resolve()
		if err == nil {
			o.Shape = object
			o.ShapeReferences, err = ref.ReferenceCount()
			o.ShapeReferencesKnown = err == nil
		}
		if err != nil {
			o.ObservationError = err.Error()
		}
	}
	if line, err := json.Marshal(o); err == nil {
		fmt.Fprintf(os.Stderr, "X5_UNIT_TRAIL %s\n", line)
	}
}
