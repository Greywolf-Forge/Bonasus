// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
)

func (a *CurrentAssets) SetRefusedModelReport(report func(file string, cause error)) {
	a.refusedReport = report
}

type modelAttempt struct {
	file    string
	opened  bool
	request *currentAssetNameRequest
	restore func() error
}

type refusedModel struct{ file, reason string }

func (e *refusedModel) Error() string { return fmt.Sprintf("model %s: %s", e.file, e.reason) }
func (e *refusedModel) Is(target error) bool {
	return target == fs.ErrNotExist
}

func (a *CurrentAssets) acquireModel(file string, flags uint32, observed *currentAssetAcquireTrace, use modelUse) (*CurrentAsset, error) {
	var attempt modelAttempt
	result, err := a.acquireModelOnce(file, flags, observed, use, &attempt)
	if err == nil || a == nil || a.refusedReport == nil || !attempt.opened {
		return result, err
	}
	if a.refused[attempt.file] == nil {
		if finish := a.finishRefusedModel(&attempt, err); finish != nil {
			return result, errors.Join(err, finish)
		}
		if a.refused == nil {
			a.refused = make(map[string]*refusedModel)
		}
		a.refused[attempt.file] = &refusedModel{file: attempt.file, reason: err.Error()}
		a.refusedReport(attempt.file, err)
	} else {
		return result, err
	}
	return a.acquireModelOnce(file, flags, observed, use, new(modelAttempt))
}

func (a *CurrentAssets) finishRefusedModel(attempt *modelAttempt, cause error) error {
	if err := finishCurrentAssetCleanupCause(cause); err != nil {
		return err
	}
	if attempt.restore != nil {
		if err := attempt.restore(); err != nil {
			return err
		}
	}
	if attempt.request != nil && !attempt.request.owner.released {
		if err := attempt.request.owner.release(); err != nil {
			return err
		}
	}

	return a.ReleaseCachedAsset(attempt.file)
}

func (a *CurrentAssets) refuseKF(result *CurrentKFSource, cause error) (*CurrentKFSource, error) {
	stopped, ok := cause.(*CurrentKFAcquisitionError)
	if !ok || stopped.frame == nil || stopped.frame.stream == nil {
		return result, cause
	}
	f := stopped.frame
	if f.memory != nil || f.cacheEntry != nil || !f.local.Borrow().IsNull() || !f.output.Borrow().IsNull() {
		return result, cause
	}
	finish := func() error {
		if err := finishCurrentAssetCleanupCause(stopped.cause); err != nil {
			return err
		}
		if err := f.stream.cleanup(); err != nil {
			return err
		}
		if err := f.stream.cleanupSourceRoots(); err != nil {
			return err
		}
		if f.lower != nil {
			if err := f.lower.Clear(); err != nil {
				return err
			}
		}
		if f.referenceSet {
			if _, err := a.issuer.replaceSourceFileReference(f.previousReference); err != nil {
				return err
			}
			f.referenceSet = false
		}
		if !f.request.released {
			return f.request.release()
		}
		return nil
	}
	if err := finish(); err != nil {
		return result, errors.Join(cause, err)
	}
	if a.refused == nil {
		a.refused = make(map[string]*refusedModel)
	}
	a.refused[f.key] = &refusedModel{file: f.key, reason: stopped.cause.Error()}
	a.refusedReport(f.key, stopped.cause)
	return nil, nil
}

func emptyModelData() []byte {
	b := []byte(nifHeaderPrefix + "20.0.0.4\n")
	word := func(values ...uint32) {
		for _, v := range values {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
	}
	short := func(v uint16) { b = binary.LittleEndian.AppendUint16(b, v) }
	one, none := math.Float32bits(1), uint32(0xffffffff)
	word(0x14000004)
	b = append(b, 1)
	word(0, 1)
	short(1)
	word(uint32(len("NiNode")))
	b = append(b, "NiNode"...)
	short(0)
	word(0)
	word(0, 0)
	word(none)
	short(0x000c)
	word(0, 0, 0)
	word(one, 0, 0, 0, one, 0, 0, 0, one)
	word(one)
	word(0)
	word(none)
	word(0, 0)
	word(1, 0)
	return b
}
