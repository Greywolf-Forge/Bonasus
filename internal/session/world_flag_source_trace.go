//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"os"

	"bonasusx5/internal/presentation"
)

type worldFlagTraceContext struct {
	freshKnown, fresh      bool
	changedKnown, changed  bool
	captureReturned        bool
	packet                 *presentation.WorldFlagRenderPacket
	sourceKey, renderClass int32
	publication            *presentation.UnitFrame
	segment, view          int
}

type worldFlagSourceObservation struct {
	SDKIdentityKnown                          bool
	Phase, RecordID, CurrentOwnerID, HolderID string
	Incarnation                               uint32
	Serial, UnitRevision, VisualRevision      uint64
	Pooled, Retiring                          bool
	FreshKnown, Fresh, ChangedKnown, Changed  bool
	FrameKnown                                bool
	FrameIncarnation                          uint32
	FrameOrdinal                              uint64
	LastAcceptedFrameKnown                    bool
	LastAcceptedFrameIncarnation              uint32
	LastAcceptedFrameOrdinal                  uint64
	CaptureReturned                           bool
	PacketID                                  string
	SourceKey, RenderClass                    int32
	PublicationKnown                          bool
	PublicationIncarnation                    uint32
	PublicationOrdinal                        uint64
	Segment, View                             int
	Error                                     string
}

func (f *worldFlagRecord) sourceObservation(phase string, c worldFlagTraceContext, cause error) worldFlagSourceObservation {
	o := worldFlagSourceObservation{
		Phase: phase, RecordID: fmt.Sprintf("%p", f), CurrentOwnerID: fmt.Sprintf("%p", f.current), HolderID: fmt.Sprintf("%p", f.holder),
		SDKIdentityKnown: f.holder != nil && f.state.Serial != 0,
		Incarnation:      f.incarnation, Serial: f.state.Serial, UnitRevision: f.state.UnitRevision,
		Pooled: f.pooled, Retiring: f.retiring,
		FreshKnown: c.freshKnown, Fresh: c.fresh, ChangedKnown: c.changedKnown, Changed: c.changed,
		CaptureReturned: c.captureReturned, PacketID: fmt.Sprintf("%p", c.packet), SourceKey: c.sourceKey, RenderClass: c.renderClass,
	}
	if h := f.host; h != nil {
		o.VisualRevision = h.entities.visualRevision
		if frame := h.unitFrame.activeFrame; frame != nil {
			o.FrameKnown, o.FrameIncarnation, o.FrameOrdinal = true, frame.Incarnation, frame.Ordinal
		}

		if h.unitFrame.initialized && h.unitFrame.ordinal != 0 {
			o.LastAcceptedFrameKnown = true
			o.LastAcceptedFrameIncarnation, o.LastAcceptedFrameOrdinal = h.unitFrame.incarnation, h.unitFrame.ordinal
		}
	}
	if c.publication != nil {
		o.PublicationKnown = true
		o.PublicationIncarnation, o.PublicationOrdinal = c.publication.Incarnation, c.publication.Ordinal
		o.Segment, o.View = c.segment, c.view
	}
	if cause != nil {
		o.Error = cause.Error()
	}
	return o
}

func (f *worldFlagRecord) traceSourceLifecycle(phase string, c worldFlagTraceContext, cause error) {
	if !traceUnitModelCall || f == nil {
		return
	}
	o := f.sourceObservation(phase, c, cause)
	if line, err := json.Marshal(o); err == nil {
		fmt.Fprintf(os.Stderr, "X5_WORLD_FLAG_SOURCE %s\n", line)
	}
}
