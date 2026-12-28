//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"

	"bonasusx5/internal/nap"
)

var traceUnitModelCall = os.Getenv("X5_TRACE_UNIT_MODEL_CALL") == "1"
var unitModelCallEpoch = func() time.Time {
	if traceUnitModelCall {
		return time.Now()
	}
	return time.Time{}
}()

type unitModelCallObservation struct {
	Stage                string
	Requested            string
	AcquireFlags         uint32
	TraceElapsedNS       int64
	DurationNS           int64
	CacheHit             string
	OutputPresent        bool
	Reference            nap.AssetRef
	CleanupHandlePresent bool
	Error                string
}

type unitModelCallIdentity struct {
	Unit               UnitRef
	Incarnation        uint32
	Serial, Generation uint64
	MemberOrdinal      int
	FrameKnown         bool
	FrameIncarnation   uint32
	FrameOrdinal       uint64
}

type unitModelCallTrace struct {
	unitModelCallIdentity
	Call unitModelCallObservation
}

type unitModelAcquireTrace struct {
	unitModelCallIdentity
	Requested      string
	AcquireFlags   uint32
	TraceElapsedNS int64
	Acquire        nap.CurrentAssetAcquireObservation
}

func (sub *unitSubRuntime) beginUnitModelCall(q unitSubQueries, file string, flags uint32) (func(*nap.CurrentAsset, error), nap.CurrentAssetAcquireObserver) {
	if sub == nil || sub.owner == nil || q.host == nil || q.body == nil {
		return nil, nil
	}
	identity := unitModelCallIdentity{
		Unit: q.body.Unit, Incarnation: sub.owner.incarnation,
		Serial: sub.owner.serial, Generation: sub.owner.generation, MemberOrdinal: sub.ordinal,
	}
	currentIdentity := func() unitModelCallIdentity {
		observation := identity
		if frame := q.host.unitFrame.activeFrame; frame != nil {
			observation.FrameKnown = true
			observation.FrameIncarnation, observation.FrameOrdinal = frame.Incarnation, frame.Ordinal
		}
		return observation
	}
	emit := func(call unitModelCallObservation) {
		observation := unitModelCallTrace{unitModelCallIdentity: currentIdentity(), Call: call}
		if line, err := json.Marshal(observation); err == nil {
			fmt.Fprintf(os.Stderr, "X5_UNIT_MODEL_CALL %s\n", line)
		}
	}
	observe := func(phase nap.CurrentAssetAcquireObservation) {
		observation := unitModelAcquireTrace{
			unitModelCallIdentity: currentIdentity(),
			Requested:             file, AcquireFlags: flags,
			TraceElapsedNS: time.Since(unitModelCallEpoch).Nanoseconds(),
			Acquire:        phase,
		}
		if line, err := json.Marshal(observation); err == nil {
			fmt.Fprintf(os.Stderr, "X5_UNIT_MODEL_ACQUIRE %s\n", line)
		}
	}
	call := unitModelCallObservation{
		Stage: "begin", Requested: file, AcquireFlags: flags, CacheHit: "UNKNOWN",
		TraceElapsedNS: time.Since(unitModelCallEpoch).Nanoseconds(),
	}
	emit(call)
	started := time.Now()
	end := func(asset *nap.CurrentAsset, err error) {
		ended := time.Now()
		call.Stage = "end"
		call.TraceElapsedNS = ended.Sub(unitModelCallEpoch).Nanoseconds()
		call.DurationNS = ended.Sub(started).Nanoseconds()

		call.OutputPresent = asset != nil
		if asset != nil {
			call.Reference = asset.Reference
		}
		if err != nil {
			call.Error = err.Error()
			var cleanup interface{ FinishCleanup() error }
			call.CleanupHandlePresent = errors.As(err, &cleanup)
		}
		emit(call)
	}
	return end, observe
}

type unitModelCallerFailureTrace struct {
	unitModelCallIdentity
	UnitKnown                                        bool
	Stage, Error, File, NIF, Shader, KFM, ShadowFile string
	Root, Selected, Wrapper, Shadow                  int
	SourceReference, ShadowReference                 nap.AssetRef
	Origin, ShadowOrigin, ModelOrigin                string
	ModelPath                                        string
	ModelReference                                   nap.AssetRef
	KFMOutput, ActorOutput, ModelOutput              bool
	ModelArgument, SwitchLocal                       bool
	QueueKnown, NeedsApply, CommandPresent, Hidden   bool
	CommandKind                                      int
	Callers                                          []string
}

func (sub *unitSubRuntime) traceModelCallerFailure(stage string, cause error) {
	if sub == nil || sub.owner == nil {
		return
	}
	o := unitModelCallerFailureTrace{
		unitModelCallIdentity: unitModelCallIdentity{
			Incarnation: sub.owner.incarnation, Serial: sub.owner.serial,
			Generation: sub.owner.generation, MemberOrdinal: sub.ordinal,
		},
		Stage: stage, File: sub.file, NIF: sub.art.nif, Shader: sub.art.shader,
		KFM: sub.art.kfm, ShadowFile: sub.art.shadow,
		Root: sub.root, Selected: sub.selected, Wrapper: sub.wrapper, Shadow: sub.shadow,
		SourceReference: sub.sourceReference, ShadowReference: sub.shadowReference,
		Origin: fmt.Sprintf("%p", sub.origin), ShadowOrigin: fmt.Sprintf("%p", sub.shadowOrigin),
		KFMOutput: sub.kfmOutput != nil, ActorOutput: sub.actorOutput != nil,
		ModelOutput: sub.modelOutput != nil, ModelArgument: !sub.modelArgument.Borrow().IsNull(),
		SwitchLocal: !sub.switchLocal.Borrow().IsNull(),
	}
	if cause != nil {
		o.Error = cause.Error()
	}
	if binding := sub.owner.binding; binding != nil && binding.UnitBody != nil && binding.UnitBody.runtime == sub.owner {
		o.Unit, o.UnitKnown = binding.UnitBody.Unit, true
	}
	if host := sub.owner.host; host != nil && host.unitFrame.activeFrame != nil {
		o.FrameKnown = true
		o.FrameIncarnation, o.FrameOrdinal = host.unitFrame.activeFrame.Incarnation, host.unitFrame.activeFrame.Ordinal
	}
	if asset := sub.modelOutput; asset != nil {
		o.ModelPath, o.ModelReference, o.ModelOrigin = asset.Path, asset.Reference, fmt.Sprintf("%p", asset.Origin)
	}
	if sub.unitSubQueueOwner != nil {
		o.QueueKnown, o.NeedsApply = true, sub.needsApply
		if len(sub.queue) != 0 && sub.queue[0] != nil {
			o.CommandPresent, o.CommandKind, o.Hidden = true, int(sub.queue[0].kind), sub.queue[0].hidden
		}
	}
	var pcs [12]uintptr
	n := runtime.Callers(2, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		o.Callers = append(o.Callers, fmt.Sprintf("%s:%d", frame.Function, frame.Line))
		if !more {
			break
		}
	}
	if line, err := json.Marshal(o); err == nil {
		fmt.Fprintf(os.Stderr, "X5_UNIT_MODEL_FAILURE %s\n", line)
	}
}
