// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"io/fs"
)

type CurrentKFLoadObservation struct {
	Reference                                          AssetRef
	Opened, CacheHit, Linked, Selected, StreamReleased bool
	Footer                                             []int32
	FirstType                                          string
}

type currentKFAcquisition struct {
	request                                                     currentNameOwner
	assets                                                      *CurrentAssets
	key                                                         string
	flags                                                       uint32
	phase                                                       string
	previousReference                                           string
	referenceSet                                                bool
	local, lower, cacheArgument, cacheValue, cacheEntry, output *CurrentControllerSequenceSlot
	source                                                      *CurrentKFSource
	stream                                                      *currentSourceStream
	rawClone                                                    *currentControllerSequence
	memory                                                      *currentKFMemoryRoundtrip
	prefix                                                      *CurrentKFSource
	observation                                                 *CurrentKFLoadObservation
}

type CurrentKFAcquisitionError struct {
	cause error
	frame *currentKFAcquisition
}

func (e *CurrentKFAcquisitionError) Error() string {
	if e == nil || e.frame == nil {
		return "CURRENT KF acquisition stopped"
	}
	return fmt.Sprintf("CURRENT KF %s stopped at %s: %v", e.frame.key, e.frame.phase, e.cause)
}
func (e *CurrentKFAcquisitionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}
func (e *CurrentKFAcquisitionError) Prefix() *CurrentKFSource {
	if e == nil || e.frame == nil {
		return nil
	}
	return e.frame.prefix
}
func (f *currentKFAcquisition) stopped(cause error) (*CurrentKFSource, error) {
	prefix := &CurrentKFSource{Path: f.key, root: f.output}
	if f.source != nil {
		*prefix = *f.source
		prefix.root = f.output
	}
	prefix.cacheCell = nil
	f.prefix = prefix
	e := &CurrentKFAcquisitionError{cause: cause, frame: f}
	prefix.pending = e
	return prefix, e
}

func (a *CurrentAssets) AcquireKF(file string, flags uint32) (*CurrentKFSource, error) {
	return a.AcquireKFObserved(file, flags, nil)
}

func (a *CurrentAssets) AcquireKFObserved(file string, flags uint32, observation *CurrentKFLoadObservation) (*CurrentKFSource, error) {
	if observation != nil {
		*observation = CurrentKFLoadObservation{}
	}
	if a != nil && a.refused[sourceCString(file)] != nil {
		return nil, nil
	}
	result, err := a.acquireKFOnce(file, flags, observation)
	if err == nil || a == nil || a.refusedReport == nil {
		return result, err
	}
	return a.refuseKF(result, err)
}

func (a *CurrentAssets) acquireKFOnce(file string, flags uint32, observation *CurrentKFLoadObservation) (result *CurrentKFSource, err error) {
	if a == nil || a.catalog == nil || a.issuer == nil {
		return nil, errors.New("uninitialized CURRENT KF asset owner")
	}
	key := sourceCString(file)
	f := &currentKFAcquisition{assets: a, key: key, flags: flags, phase: "KF: acquire request",
		observation: observation,
		request:     currentNameOwner{manager: a.issuer.currentNames()},
		local:       new(CurrentControllerSequenceSlot), output: new(CurrentControllerSequenceSlot)}
	defer func() {
		if err != nil {
			result, err = f.stopped(err)
		}
	}()
	if err = f.request.manager.load(&f.request, currentNameLiteral(key, true)); err != nil {
		return nil, err
	}
	key, _, err = f.request.value()
	if err != nil {
		return nil, err
	}
	f.key, f.phase = key, "KF: lookup"
	entry, hit := a.cachedKF[key]
	if flags&1 != 0 {
		hit = false
	}
	if hit {
		if entry == nil || entry.root == nil {
			return nil, unsupportedCurrent("KF cache entry has no actual payload slot")
		}
		f.source = entry
		if observation != nil {
			observation.CacheHit, observation.Reference = true, entry.Reference
		}
		if err = f.local.Set(entry.root.Borrow()); err != nil {
			return nil, err
		}
	} else {
		f.phase = "KF: load source"
		f.source, err = a.loadKFFileForAssets(f)
		if err != nil {
			return nil, err
		}
		if f.source != nil {
			f.lower = f.source.root
		}
		f.phase = "KF: copy loader output"
		if err = f.local.Set(f.lower.Borrow()); err != nil {
			return nil, err
		}
		f.phase = "KF: release loader output"
		if err = f.lower.Clear(); err != nil {
			return nil, err
		}
		if !f.local.Borrow().IsNull() && flags&0x20 != 0 {
			f.phase = "KF: prepare cache arguments"
			f.cacheArgument, f.cacheValue = new(CurrentControllerSequenceSlot), new(CurrentControllerSequenceSlot)
			if err = f.cacheArgument.Set(f.local.Borrow()); err != nil {
				return nil, err
			}
			if err = f.cacheValue.Set(f.cacheArgument.Borrow()); err != nil {
				return nil, err
			}
			if a.cachedKF == nil {
				a.cachedKF = make(map[string]*CurrentKFSource)
			}
			old, found := a.cachedKF[key]
			if found {
				if old == nil || old.root == nil {
					return nil, unsupportedCurrent("KF replacement cache entry has no payload owner")
				}
				f.cacheEntry = old.root
			} else {
				f.cacheEntry = new(CurrentControllerSequenceSlot)
			}
			f.phase = "KF: store sequence"
			if err = f.cacheEntry.Set(f.cacheValue.Borrow()); err != nil {
				return nil, err
			}
			f.phase = "KF: release inner cache argument"
			if err = f.cacheValue.Clear(); err != nil {
				return nil, err
			}
			cache := *f.source
			cache.root = f.cacheEntry
			if found {
				cache.cacheCell = old.cacheCell
			} else {
				cache.cacheCell = a.publishKFCacheCell(key, f.cacheEntry)
			}
			a.cachedKF[key] = &cache
			f.phase = "KF: release outer cache argument"
			if err = f.cacheArgument.Clear(); err != nil {
				return nil, err
			}
		}
	}
	if !f.local.Borrow().IsNull() {

		if flags&2 != 0 {
			var memorySource *CurrentKFSource
			memorySource, err = a.roundtripKFMemory(f)
			if err != nil {
				return nil, err
			}
			f.phase = "KF: retain in-memory sequence"
			if err = f.local.Set(f.memory.outerOutput.Borrow()); err != nil {
				return nil, err
			}
			a.kfMemoryCopies++
			f.phase = "KF: name in-memory copy"
			p := f.local.Borrow().sequence
			if p == nil {
				return nil, unsupportedCurrent("memory KF returned NULL before its required name dereference")
			}

			name, present, readErr := p.nameOwner.physicalValue(p.namePresent)
			if readErr != nil {
				return nil, readErr
			}
			if !present {
				return nil, unsupportedCurrent("KF: cannot format %%s_copy without a sequence name")
			}
			if err = p.replaceName(false, currentNameLiteral(name+"_copy", true)); err != nil {
				return nil, err
			}
			f.phase = "KF: release in-memory result"
			if err = f.memory.outerOutput.Clear(); err != nil {
				return nil, err
			}
			f.source = memorySource
		} else if flags&4 != 0 {
			f.phase = "KF: clone sequence"
			f.rawClone, err = a.issuer.cloneCurrentSequenceNative(f.local.Borrow().sequence)
			if err != nil {
				return nil, err
			}
			if a.extendedNAP != nil && f.rawClone != nil {
				f.phase = "KF: copy unbound LookAt names"
				if err = a.copyUnboundKFAims(key, f.local.Borrow().sequence, f.rawClone); err != nil {
					return nil, err
				}
			}
			f.phase = "KF: retain sequence clone"
			if err = f.local.Set(CurrentControllerSequenceReference{sequence: f.rawClone}); err != nil {
				return nil, err
			}
			a.kfNativeClones++
			f.phase = "KF: set clone name"
			p := f.local.Borrow().sequence
			if p == nil {
				return nil, unsupportedCurrent("native KF clone returned NULL before its required name dereference")
			}
			name, _, readErr := p.nameOwner.physicalValue(p.namePresent)
			if readErr != nil {
				return nil, readErr
			}
			if err = p.replaceName(false, currentNameLiteral(name+"_clone", true)); err != nil {
				return nil, err
			}
		}
	}
	f.phase = "KF: release request"
	if err = f.request.release(); err != nil {
		return nil, err
	}
	f.phase = "KF: return sequence"
	if err = f.output.Set(f.local.Borrow()); err != nil {
		return nil, err
	}
	f.phase = "KF: release local reference"
	if err = f.local.Clear(); err != nil {
		return nil, err
	}
	if f.output.Borrow().IsNull() {
		return nil, nil
	}
	if f.source == nil {
		return nil, errors.New("physical KF output lost its immutable acquisition view")
	}
	result = &CurrentKFSource{}
	*result = *f.source
	result.root = f.output
	result.cacheCell = nil
	f.phase = "complete"
	return result, nil
}

func (a *CurrentAssets) ReleaseCachedKF(file string) error {
	if a == nil {
		return errors.New("uninitialized CURRENT KF asset owner")
	}
	key := sourceCString(file)
	entry, found := a.cachedKF[key]
	if !found {
		return nil
	}
	if entry == nil || entry.root == nil {
		return unsupportedCurrent("KF cache entry has no physical owner")
	}
	if err := entry.root.Clear(); err != nil {
		return err
	}
	delete(a.cachedKF, key)
	a.retireReleasedKFCacheCell(entry.cacheCell)
	return nil
}

func (a *CurrentAssets) loadKFFileForAssets(f *currentKFAcquisition) (*CurrentKFSource, error) {
	s, err := newCurrentSourceStreamOwner(a.issuer)
	f.stream = s
	if err != nil {
		return nil, err
	}
	s.kfSource, s.kfAfterFooter = true, true
	f.phase = "KF: save search context"
	f.previousReference, err = a.issuer.replaceSourceFileReference(f.key)
	if err != nil {
		return nil, err
	}
	f.referenceSet = true
	f.phase = "KF: set search path"
	if err := s.setFilename(f.key); err != nil {
		return nil, err
	}
	f.phase = "KF: open file"
	reader, opened, err := a.issuer.openCurrentSourceFile(a.catalog, s.filename)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if _, err = a.issuer.replaceSourceFileReference(f.previousReference); err != nil {
			return nil, err
		}
		f.referenceSet = false
		a.kfLoadFailures++
		f.lower = new(CurrentControllerSequenceSlot)
		if err = s.cleanup(); err != nil {
			return nil, err
		}
		if err = s.cleanupSourceRoots(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	data, ref, err := sourceBytesFromReader(reader, opened)
	if err != nil {
		return nil, err
	}
	if f.observation != nil {
		f.observation.Opened, f.observation.Reference = true, ref
	}
	source, err := a.loadKFSourceForAssets(f, data, f.key, ref)
	if source != nil {
		source.Reference, source.File.AssetRef = ref, ref
	}
	return source, err
}

func (a *CurrentAssets) loadKFSourceForAssets(f *currentKFAcquisition, data []byte, path string, ref AssetRef) (*CurrentKFSource, error) {
	header, err := DecodeNIFContainerHeader(data)
	if err != nil {
		return nil, err
	}
	if !isCurrentKFSourceVersion(header.VersionCode) || header.HasInlineRecordTypes {
		return nil, unsupportedCurrent("SOURCE KF requires its qualified 10.0.1.0, 10.1.0.0, 10.2.0.0 or 20.0.0.4 factory/Load ABI")
	}
	if len(header.RecordTypeIndices) != int(header.RecordCount) {
		return nil, errors.New("SOURCE KF factory table has inconsistent record count")
	}
	s := f.stream
	if s == nil {
		return nil, errors.New("KF: constructed stream was lost")
	}
	if err := s.beginLoad(a, header); err != nil {
		return nil, err
	}
	if _, _, err = s.constructRecords(header); err != nil {
		return nil, err
	}
	walk, err := walkNIFRecordsSource(data, header, s)
	if err != nil {
		return nil, err
	}
	if err = s.linkKFRecords(data, path, header, walk, ref); err != nil {
		return nil, err
	}
	if err = s.cleanup(); err != nil {
		return nil, err
	}
	f.phase = "KF: restore search context"
	if _, err = a.issuer.replaceSourceFileReference(f.previousReference); err != nil {
		return nil, err
	}
	f.referenceSet = false
	return a.selectKFSourceForAssets(f, data, path, header, walk)
}

func (a *CurrentAssets) selectKFSourceForAssets(f *currentKFAcquisition, data []byte, path string, header NIFContainerHeader, walk NIFRecordWalk) (*CurrentKFSource, error) {
	s := f.stream
	if s == nil || !s.closed || !s.avRootsRead {
		return nil, errors.New("KF: stream load and cleanup must finish before selection")
	}
	f.phase = "KF: read first root"
	if len(s.avRoots) == 0 {
		return nil, unsupportedCurrent("KF: first root slot is missing")
	}

	selected := CurrentControllerSequenceReference{sequence: s.avRoots[0].value.sequence}
	if o := f.observation; o != nil {
		o.Linked, o.Selected = s.linkComplete, !selected.IsNull()
		for _, root := range walk.Roots {
			o.Footer = append(o.Footer, root.Value)
		}
		if len(walk.Roots) != 0 && walk.Roots[0].Value >= 0 {
			o.FirstType = walk.Records[walk.Roots[0].Value].Type
		}
	}
	if err := s.kfCallerTemp.Set(selected); err != nil {
		return nil, err
	}
	if p := selected.sequence; p != nil {
		p.time.offset = 0
		a.kfSourceLoads++
		if err := p.replaceName(false, currentNameLiteral(path, true)); err != nil {
			return nil, err
		}
		f.phase = "KF: read first text key"
		if !p.text.value.isNull() {
			text := p.text.value.extra
			if text == nil || text.kind != "NiTextKeyExtraData" || text.current == nil || text.current.terminal {
				return nil, unsupportedCurrent("KF: text keys have no backing data")
			}
			if len(text.keys) == 0 {
				return nil, unsupportedCurrent("KF: first text key is empty")
			}
			first := sourceCString(text.keys[0].Value)
			if currentKFStartPrefix(first) {
				if err := text.replaceTextKeyName(0, currentNameLiteral("start", true)); err != nil {
					return nil, err
				}
			}
		}
	}
	f.lower = new(CurrentControllerSequenceSlot)
	f.phase = "KF: return loader result"
	if err := f.lower.Set(s.kfCallerTemp.Borrow()); err != nil {
		return nil, err
	}
	if !selected.IsNull() {
		f.source = currentKFSourceView(data, path, header, walk, 0, f.lower)
	}
	f.phase = "KF: release root and local reference"
	if err := s.cleanupSourceRoots(); err != nil {
		return f.source, err
	}
	if f.observation != nil {
		f.observation.StreamReleased = true
	}
	return f.source, nil
}

func currentKFStartPrefix(s string) bool {
	if len(s) < 5 {
		return false
	}
	for j, want := range []byte("start") {
		c := s[j]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != want {
			return false
		}
	}
	return true
}
