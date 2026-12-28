// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type currentAnimationCacheRetirement struct {
	tool    nap.CurrentKFMReference
	keys    []uint32
	index   int
	result  bool
	pending *nap.CurrentCacheForgetError
	failure error
}

func (v *CurrentAnimationWrapper) ForgetCachedSequences() (bool, error) {
	if v == nil || v.actor == nil || v.assets == nil {
		return false, errors.New("CURRENT cache walk requires its actual wrapper and asset owner")
	}
	if v.cacheRetirement == nil {
		tool := v.actor.BorrowKFM()
		keys, err := tool.ActionIDs32()
		if err != nil {
			return false, err
		}
		v.cacheRetirement = &currentAnimationCacheRetirement{tool: tool, keys: keys, result: true}
	}
	f := v.cacheRetirement
	if f.failure != nil {
		return f.result, f.failure
	}
	for f.index < len(f.keys) {
		var found bool
		var err error
		if f.pending != nil {
			found, err = f.pending.Resume()
		} else {
			resource, present, queryErr := f.tool.CurrentKFResource32(f.keys[f.index])
			if queryErr != nil {
				f.failure = queryErr
				return f.result, queryErr
			}

			if !present {
				resource = ""
			}
			found, err = v.assets.ForgetCachedKFResource(resource)
		}
		if err != nil {
			var pending *nap.CurrentCacheForgetError
			if errors.As(err, &pending) {
				f.pending = pending
			} else {
				f.failure = err
			}
			return f.result, err
		}
		f.result = f.result && found
		f.pending = nil
		f.index++
	}
	return f.result, nil
}
