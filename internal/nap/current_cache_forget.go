// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"strings"
)

type CurrentCacheForgetError struct {
	cause error
	frame *currentCacheForget
}

func (e *CurrentCacheForgetError) Error() string {
	if e == nil || e.frame == nil {
		return "CURRENT cache forget stopped"
	}
	return fmt.Sprintf("CURRENT cache forget %q stopped at %s: %v", e.frame.argument.value, e.frame.phaseName(), e.cause)
}

func (e *CurrentCacheForgetError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *CurrentCacheForgetError) Resume() (bool, error) {
	if e == nil || e.frame == nil {
		return false, errors.New("missing CURRENT cache forget frame")
	}
	return e.frame.run()
}

func (a *CurrentAssets) ForgetCachedAVName(name string) (bool, error) {
	return a.forgetCurrentCache(name, false)
}

func (a *CurrentAssets) ForgetCachedKFResource(resource string) (bool, error) {
	return a.forgetCurrentCache(resource, true)
}

type currentCacheForget struct {
	assets          *CurrentAssets
	kf              bool
	argument        currentKFMString
	request         *currentKFMString
	localAV         *CurrentAVSlot
	localKF         *CurrentControllerSequenceSlot
	entryAV         *CurrentAsset
	entryKF         *CurrentKFSource
	cell            *currentAssetsCacheCell
	lookupAV        CurrentAVReference
	lookupKF        CurrentControllerSequenceReference
	lookupValueRead bool
	phase           uint8
	hit             bool
	result          bool
}

const (
	cacheForgetIntern uint8 = iota
	cacheForgetLookup
	cacheForgetLookupOutput
	cacheForgetRemove
	cacheForgetKeyCallback
	cacheForgetPayload
	cacheForgetRecycle
	cacheForgetKeySuffix
	cacheForgetLocal
	cacheForgetCString
	cacheForgetDone
)

func (f *currentCacheForget) phaseName() string {
	return [...]string{
		"cache eviction: get request", "owning lookup", "lookup output assignment", "cache eviction: unlink entry",
		"cache eviction: release key", "cache eviction: release payload", "cache eviction: update slot count",
		"request key suffix", "local DEC", "CString terminal", "complete",
	}[f.phase]
}

func trimCurrentCacheForgetName(value string) string {
	value = sourceCString(value)
	offset := strings.Index(value, "_copy")
	if offset < 0 {
		offset = strings.Index(value, "_clone")
	}
	if offset > 0 {
		return value[:offset]
	}
	return value
}

func (a *CurrentAssets) forgetCurrentCache(value string, kf bool) (bool, error) {
	if a == nil || a.issuer == nil {
		return false, errors.New("uninitialized CURRENT cache owner")
	}
	f := &currentCacheForget{
		assets: a, kf: kf,
		argument: currentKFMString{value: trimCurrentCacheForgetName(value), present: true},
	}

	if kf {
		f.localKF = new(CurrentControllerSequenceSlot)
	}
	return f.run()
}

func (f *currentCacheForget) stopped(cause error) (bool, error) {
	return f.result, &CurrentCacheForgetError{cause: cause, frame: f}
}

func (f *currentCacheForget) run() (bool, error) {
	for {
		switch f.phase {
		case cacheForgetIntern:

			if f.request != nil {
				return f.stopped(unsupportedCurrent("cache Forget retains an interrupted request acquisition"))
			}
			request := newCurrentKFMName(f.assets.issuer)
			f.request = &request
			if err := f.request.loadInterned(f.assets.issuer.currentNames(), f.argument.value, true); err != nil {
				return f.stopped(err)
			}
			if f.kf {

				f.assets.issuer.profileMu.Lock()
				f.assets.issuer.retainedCacheRequests = append(f.assets.issuer.retainedCacheRequests, f.request)
				f.assets.issuer.profileMu.Unlock()
			} else {
				f.localAV = new(CurrentAVSlot)
			}
			f.phase = cacheForgetLookup
		case cacheForgetLookup:
			if f.request.present {
				if f.kf {
					f.entryKF, f.hit = f.assets.cachedKF[f.request.value]
				} else {
					f.entryAV, f.hit = f.assets.cached[f.request.value]
				}
			}
			f.phase = cacheForgetLookupOutput
		case cacheForgetLookupOutput:
			if f.hit {
				if f.kf {
					if !f.lookupValueRead {
						if f.entryKF == nil || f.entryKF.root == nil {
							return f.stopped(unsupportedCurrent("KF cache lookup has no actual payload slot"))
						}
						f.lookupKF = f.entryKF.root.Borrow()
						f.lookupValueRead = true
					}
					if err := f.localKF.Set(f.lookupKF); err != nil {
						return f.stopped(err)
					}
				} else {
					if !f.lookupValueRead {
						if f.entryAV == nil || f.entryAV.root == nil {
							return f.stopped(unsupportedCurrent("AV cache lookup has no actual payload slot"))
						}
						f.lookupAV = f.entryAV.root.Borrow()
						f.lookupValueRead = true
					}
					if err := f.localAV.Set(f.lookupAV); err != nil {
						return f.stopped(err)
					}
				}
			}
			f.phase = cacheForgetRemove
		case cacheForgetRemove:
			if !f.hit {
				f.phase = cacheForgetKeySuffix
				continue
			}

			if f.kf {
				entry, found := f.assets.cachedKF[f.request.value]
				if !found {
					f.phase = cacheForgetKeySuffix
					continue
				}
				if entry == nil || entry.root == nil || entry.cacheCell == nil ||
					!entry.cacheCell.linked || entry.cacheCell.recycled ||
					!entry.cacheCell.keyPresent || entry.cacheCell.key != f.request.value ||
					entry.cacheCell.kf != entry.root {
					return f.stopped(unsupportedCurrent("KF cache remove has no reached publication cell"))
				}
				f.entryKF, f.cell = entry, entry.cacheCell
				delete(f.assets.cachedKF, f.request.value)
			} else {
				entry, found := f.assets.cached[f.request.value]
				if !found {
					f.phase = cacheForgetKeySuffix
					continue
				}
				if entry == nil || entry.root == nil || entry.cacheCell == nil ||
					!entry.cacheCell.linked || entry.cacheCell.recycled ||
					!entry.cacheCell.keyPresent || entry.cacheCell.key != f.request.value ||
					entry.cacheCell.av != entry.root {
					return f.stopped(unsupportedCurrent("AV cache remove has no reached publication cell"))
				}
				f.entryAV, f.cell = entry, entry.cacheCell
				delete(f.assets.cached, f.request.value)
			}
			f.cell.linked = false
			f.phase = cacheForgetKeyCallback
		case cacheForgetKeyCallback:

			f.phase = cacheForgetPayload
		case cacheForgetPayload:
			var err error
			if f.kf {
				err = f.entryKF.root.Clear()
			} else {
				err = f.entryAV.root.Clear()
			}
			if err != nil {
				return f.stopped(err)
			}
			f.phase = cacheForgetRecycle
		case cacheForgetRecycle:
			f.assets.recycleCacheCell(f.cell)
			if f.kf {
				f.assets.cachedKFCount--
			} else {
				f.assets.cachedAVCount--
			}
			f.result = true

			f.phase = cacheForgetKeySuffix
		case cacheForgetKeySuffix:
			if !f.kf {

				if err := f.request.release(); err != nil {
					return f.stopped(err)
				}
			}
			f.phase = cacheForgetLocal
		case cacheForgetLocal:
			var err error
			if f.kf {
				err = f.localKF.Clear()
			} else {
				err = f.localAV.Clear()
			}
			if err != nil {
				return f.stopped(err)
			}
			f.phase = cacheForgetCString
		case cacheForgetCString:
			if err := f.argument.release(); err != nil {
				return f.stopped(err)
			}
			f.phase = cacheForgetDone
		case cacheForgetDone:
			return f.result, nil
		default:
			return f.stopped(errors.New("invalid CURRENT cache forget phase"))
		}
	}
}
