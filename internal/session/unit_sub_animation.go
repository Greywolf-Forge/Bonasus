//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (sub *unitSubRuntime) bindAnimationPath(call unitSubCall) (bool, error) {
	if sub.kfmOutput != nil || sub.actorOutput != nil {
		return false, errors.New("Unit animation retains an unfinished constructor caller")
	}
	assets := call.queries.host.graphicsAssets
	if assets == nil {
		return false, errors.New("Unit animation lacks its actual graphics asset owner")
	}
	var err error
	sub.kfmOutput, err = assets.AcquireKFM(sub.art.kfm, 8)
	if err != nil {
		return false, err
	}
	if sub.kfmOutput == nil {

		return false, nil
	}
	if sub.vm == nil {
		directory, err := nap.CurrentActorSourceDirectory(sub.art.kfm)
		if err != nil {
			return false, err
		}
		var absent *nap.CurrentImport
		sub.actorOutput, _, err = absent.BindCurrentKFMReference(sub.kfmOutput.BorrowKFM(), directory)
		if err != nil {
			return false, err
		}
		sub.vm, err = presentation.NewUnitAnimationPath(sub.actorOutput, assets, 0)
		if err != nil {
			return false, err
		}
		sub.actorOutput = nil
		if traceUnitKFCall {
			sub.vm.SetKFCallObserver(sub.unitKFCallObserver(call.queries))
		}
		pageMax, err := call.queries.pageMax()
		if err != nil {
			return false, err
		}
		sub.vm.SetPageMax(pageMax)
	}

	bound, err := sub.vm.Rebind(sub.origin, sub.origin.Root())
	if err != nil {
		return false, err
	}
	if !bound {

		if err := sub.vm.Destroy(); err != nil {
			return false, err
		}
		sub.vm = nil
		sub.association.reset()
	}
	return bound, nil
}

func (sub *unitSubRuntime) releaseAnimationKFMOutput() error {
	if sub.kfmOutput == nil {
		return nil
	}
	if err := sub.kfmOutput.ReleaseRoot(); err != nil {
		return err
	}
	sub.kfmOutput = nil
	return nil
}
