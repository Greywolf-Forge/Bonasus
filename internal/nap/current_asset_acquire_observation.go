// SPDX-License-Identifier: MIT
package nap

import "time"

type CurrentAssetAcquireObserver func(CurrentAssetAcquireObservation)

type CurrentAssetAcquireObservation struct {
	Phase              string
	Stage              string
	DurationNS         int64
	CacheKnown         bool
	CacheHit           bool
	LoadFlagsKnown     bool
	LoadFlags          uint32
	ReferenceKnown     bool
	Reference          AssetRef
	CachePublished     bool
	PendingClear       bool
	OutputKnown        bool
	OutputPresent      bool
	Error              string
	OperationError     string
	CleanupReturnError string
}

type currentAssetAcquireTrace struct {
	observe CurrentAssetAcquireObserver
	value   CurrentAssetAcquireObservation
}

func (a *CurrentAssets) AcquireObserved(file string, flags uint32, observer CurrentAssetAcquireObserver) (*CurrentAsset, error) {
	return a.acquireObserved(file, flags, observer, ordinaryModel)
}

func (a *CurrentAssets) acquireObserved(file string, flags uint32, observer CurrentAssetAcquireObserver, use modelUse) (*CurrentAsset, error) {
	if observer == nil {
		return a.acquireModel(file, flags, nil, use)
	}
	trace := currentAssetAcquireTrace{observe: observer}
	started := trace.begin("acquire")
	result, err := a.acquireModel(file, flags, &trace, use)
	trace.value.OutputKnown, trace.value.OutputPresent = true, result != nil
	if result != nil {
		trace.value.ReferenceKnown, trace.value.Reference = true, result.Reference
	}
	if err != nil && trace.value.OperationError == "" {
		trace.value.OperationError = err.Error()
	}
	trace.end("acquire", started, err)
	return result, err
}

func (t *currentAssetAcquireTrace) begin(phase string) time.Time {
	if t == nil {
		return time.Time{}
	}
	event := t.value
	event.Phase, event.Stage = phase, "begin"
	t.observe(event)
	return time.Now()
}

func (t *currentAssetAcquireTrace) end(phase string, started time.Time, err error) {
	if t == nil {
		return
	}
	elapsed := time.Since(started).Nanoseconds()
	event := t.value
	event.Phase, event.Stage, event.DurationNS = phase, "end", elapsed
	if err != nil {
		event.Error = err.Error()
	}
	if phase == "cleanup" {
		t.value.CleanupReturnError = event.Error
		event.CleanupReturnError = event.Error
	}
	t.observe(event)
}

func (t *currentAssetAcquireTrace) beginCleanup(cause error, pending, published bool) time.Time {
	if t == nil {
		return time.Time{}
	}
	t.value.OperationError = cause.Error()
	t.value.PendingClear, t.value.CachePublished = pending, published
	return t.begin("cleanup")
}
