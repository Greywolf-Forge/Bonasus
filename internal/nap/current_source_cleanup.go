// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentSourceCleanupError struct {
	cause         error
	stream        *currentSourceStream
	unpublished   *CurrentImport
	unpublishedKF *CurrentControllerSequenceSlot
	finished      bool
}

func (e *CurrentSourceCleanupError) Error() string {
	if e == nil || e.cause == nil {
		return "SOURCE cleanup is pending"
	}
	return "SOURCE cleanup is pending: " + e.cause.Error()
}
func (e *CurrentSourceCleanupError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *CurrentSourceCleanupError) FinishCleanup() error {
	if e == nil || e.finished {
		return nil
	}
	var capsule *currentCollisionVolumeLoad
	if errors.As(e.cause, &capsule) {
		return capsule
	}
	if e.stream != nil && e.stream.collisionVolumeLoad != nil {
		return e.stream.collisionVolumeLoad
	}
	var fileSearch *currentSourceFileSearchFrame
	if errors.As(e.cause, &fileSearch) {
		return fileSearch
	}
	var runtime *currentSourceRuntimePostLinkFrame
	if errors.As(e.cause, &runtime) {
		return runtime
	}
	if e.stream != nil && e.stream.postLinkRuntime != nil {
		return e.stream.postLinkRuntime
	}
	var extra *currentLegacyExtraFrame
	if errors.As(e.cause, &extra) {
		return extra
	}
	if e.stream != nil && e.stream.postLinkExtra != nil {
		return e.stream.postLinkExtra
	}
	var marker *currentAssetMarkerFrame
	if errors.As(e.cause, &marker) {

		return marker
	}
	var detach *currentAssetDetachFrame
	if errors.As(e.cause, &detach) {

		if err := detach.finish(); err != nil {
			return err
		}
	}

	if err := e.stream.releasePostLinkShader(); err != nil {
		return err
	}
	if err := e.stream.cleanup(); err != nil {
		return err
	}
	if err := e.stream.cleanupSourceRoots(); err != nil {
		return err
	}

	if e.unpublished != nil && e.unpublished.sourceRoot != nil {
		if err := e.unpublished.sourceRoot.Clear(); err != nil {
			return err
		}
		e.unpublished.sourceRoot = nil
	}

	if e.unpublishedKF != nil {
		if err := e.unpublishedKF.Clear(); err != nil {
			return err
		}
		e.unpublishedKF = nil
	}
	e.finished = true
	e.stream, e.unpublished = nil, nil
	return nil
}

func (e *CurrentSourceCleanupError) PointerCleanupComplete() bool {
	return e != nil && e.cause != nil && e.finished
}
