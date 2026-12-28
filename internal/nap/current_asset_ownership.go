// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *CurrentAsset) RootReference() (CurrentAVReference, error) {
	if a == nil || a.root == nil {
		return CurrentAVReference{}, unsupportedCurrent("CURRENT asset has no acquired physical root owner")
	}
	return a.root.Borrow(), nil
}

func (a *CurrentAsset) ReleaseRoot() error {
	if a == nil || a.root == nil {
		return unsupportedCurrent("CURRENT asset has no acquired physical root owner")
	}
	return a.root.Clear()
}

func (a *CurrentAssets) ReleaseCachedAsset(file string) error {
	if a == nil {
		return errors.New("uninitialized CURRENT asset owner")
	}
	entry, found := a.cached[file]
	if !found {
		return nil
	}
	if entry == nil || entry.root == nil {
		return unsupportedCurrent("CURRENT cache entry has no physical payload owner")
	}
	if err := entry.root.Clear(); err != nil {
		return err
	}
	delete(a.cached, file)
	a.retireReleasedAVCacheCell(entry.cacheCell)
	return nil
}

type CurrentAssetCleanupError struct {
	nameRequests     []*currentAssetNameRequest
	cause            error
	slots            []*CurrentAVSlot
	next             int
	pointersFinished bool
}

func (e *CurrentAssetCleanupError) Error() string {
	if e == nil || e.cause == nil {
		return "CURRENT asset cleanup is pending"
	}
	return "CURRENT asset cleanup is pending: " + e.cause.Error()
}

func (e *CurrentAssetCleanupError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *CurrentAssetCleanupError) FinishCleanup() error {
	if e == nil || e.pointersFinished {
		return nil
	}
	for e.next < len(e.slots) {
		if slot := e.slots[e.next]; slot != nil {
			if err := slot.Clear(); err != nil {
				return err
			}
		}
		e.next++
	}
	e.slots = nil

	if err := finishCurrentAssetCleanupCause(e.cause); err != nil {
		return err
	}
	e.pointersFinished = true
	return nil
}

func (e *CurrentAssetCleanupError) PointerCleanupComplete() bool {
	return e != nil && e.cause != nil && e.pointersFinished
}

func finishCurrentAssetCleanupCause(cause error) error {
	switch e := cause.(type) {
	case interface{ FinishCleanup() error }:
		return e.FinishCleanup()
	case interface{ Unwrap() []error }:
		for _, child := range e.Unwrap() {
			if err := finishCurrentAssetCleanupCause(child); err != nil {
				return err
			}
		}
	case interface{ Unwrap() error }:
		return finishCurrentAssetCleanupCause(e.Unwrap())
	}
	return nil
}

func abandonCurrentAssetSlots(cause error, pending bool, slots ...*CurrentAVSlot) error {
	e := &CurrentAssetCleanupError{cause: cause, slots: slots}
	var cleanup interface{ FinishCleanup() error }
	if pending || errors.As(cause, &cleanup) {
		return e
	}
	if err := e.FinishCleanup(); err != nil {
		e.cause = errors.Join(cause, err)
		return e
	}
	return cause
}
