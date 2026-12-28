//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func unitModelCallerCleanupSupported(cause error) bool {
	if cause == nil {
		return true
	}
	switch e := cause.(type) {
	case *nap.CurrentAssetCleanupError:
		return e != nil && e.Unwrap() != nil && unitModelCallerCleanupSupported(e.Unwrap())
	case *nap.CurrentSourceCleanupError:
		return e != nil && e.Unwrap() != nil && unitModelCallerCleanupSupported(e.Unwrap())
	case *nap.CurrentUnitShadowMaterialCleanupError:
		return e != nil && e.CleanupComplete()
	case *nap.CurrentKFMAcquisitionError:
		return false
	case interface{ FinishCleanup() error }:
		return false
	case interface{ FinishCaller() error }:
		return false
	}
	if provider, ok := cause.(interface{ As(any) bool }); ok {
		var pending interface{ FinishCleanup() error }
		if provider.As(&pending) {
			return false
		}
	}
	switch e := cause.(type) {
	case interface{ Unwrap() []error }:
		for _, child := range e.Unwrap() {
			if !unitModelCallerCleanupSupported(child) {
				return false
			}
		}
	case interface{ Unwrap() error }:
		return unitModelCallerCleanupSupported(e.Unwrap())
	}
	return true
}

func finishUnitModelLowerCleanup(cause error) error {
	switch e := cause.(type) {
	case *nap.CurrentAssetCleanupError:
		return e.FinishCleanup()
	case *nap.CurrentSourceCleanupError:
		return e.FinishCleanup()
	case *nap.CurrentUnitShadowMaterialCleanupError:
		return nil
	case interface{ Unwrap() []error }:
		for _, child := range e.Unwrap() {
			if err := finishUnitModelLowerCleanup(child); err != nil {
				return err
			}
		}
	case interface{ Unwrap() error }:
		return finishUnitModelLowerCleanup(e.Unwrap())
	}
	return nil
}

func (sub *unitSubRuntime) finishModelCallerLocals() error {
	if !unitModelCallerCleanupSupported(sub.failed) {
		return errors.Join(sub.failed, &nap.UnsupportedCurrent{Operation: "Unit model caller cleanup has an unqualified continuation"})
	}
	if err := finishUnitModelLowerCleanup(sub.failed); err != nil {
		return err
	}
	if unitModelCallerCleanupPending(sub.failed) {
		return errors.Join(sub.failed, &nap.UnsupportedCurrent{Operation: "Unit model caller cleanup lacks completed pointer obligations"})
	}

	if err := sub.modelArgument.Clear(); err != nil {
		return err
	}
	if sub.modelOutput != nil {
		if err := sub.modelOutput.ReleaseRoot(); err != nil {
			return err
		}
		sub.modelOutput = nil
	}
	if err := sub.switchLocal.Clear(); err != nil {
		return err
	}
	if sub.actorOutput != nil {
		if err := sub.actorOutput.Destroy(); err != nil {
			return err
		}
		sub.actorOutput = nil
	}
	return sub.releaseAnimationKFMOutput()
}

func (sub *unitSubRuntime) retireWithModelCallerLocals() error {
	if sub.failed != nil {
		if err := sub.finishModelCallerLocals(); err != nil {
			return errors.Join(sub.failed, err)
		}
	}
	return sub.retireRuntime()
}
