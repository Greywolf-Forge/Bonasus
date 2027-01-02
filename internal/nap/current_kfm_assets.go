// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"bonasusx5/internal/assets"
)

type CurrentResourceFailure struct {
	File, Message string
	Code          uint32
	Reference     AssetRef
}

func (a *CurrentAssets) SetResourceManagerLog(log func(CurrentResourceFailure) error) {
	a.resourceLog = log
}

type CurrentKFMSource struct {
	Manager    *KFMManager
	Reference  AssetRef
	Path       string
	sourceData []byte
	root       *CurrentKFMSlot
	pending    *CurrentKFMAcquisitionError
	cacheKey   *currentKFMCacheKey
}

func (s *CurrentKFMSource) BorrowKFM() CurrentKFMReference {
	if s == nil {
		return CurrentKFMReference{}
	}
	return s.root.Borrow()
}
func (s *CurrentKFMSource) ReleaseRoot() error {
	if s == nil || s.root == nil {
		return unsupportedCurrent("CURRENT KFM has no acquired physical Tool owner")
	}
	if s.pending != nil {
		return unsupportedCurrent("interrupted KFM acquisition requires its retained native frame")
	}
	return s.root.Clear()
}

type currentKFMCacheKey struct {
	value   string
	retains []*currentKFMString
}

type currentKFMAcquisition struct {
	issuer                                               *EffectIssuer
	cacheKey                                             *currentKFMCacheKey
	assets                                               *CurrentAssets
	key                                                  string
	keyOwner                                             *currentKFMString
	flags                                                uint32
	phase                                                string
	local, cacheArgument, cacheValue, cacheEntry, output *CurrentKFMSlot
	raw                                                  *currentKFMTool
	lower                                                *currentKFMLoadFrame
	source, prefix                                       *CurrentKFMSource
	diagnostic                                           currentKFMString
}
type currentKFMLoadFrame struct {
	initialPath string
	reader      io.ReadCloser
	opened      assets.Source
	data        []byte
	reference   AssetRef
	binary      *currentKFMBinaryFrame
	text        *currentKFMTextFrame
	closed      bool
	code        uint32
	codeKnown   bool
}

type CurrentKFMAcquisitionError struct {
	cause error
	frame *currentKFMAcquisition
}

func (e *CurrentKFMAcquisitionError) Error() string {
	if e == nil || e.frame == nil {
		return "CURRENT KFM acquisition stopped"
	}
	return fmt.Sprintf("CURRENT KFM %s stopped at %s: %v", e.frame.key, e.frame.phase, e.cause)
}
func (e *CurrentKFMAcquisitionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}
func (e *CurrentKFMAcquisitionError) Prefix() *CurrentKFMSource {
	if e == nil || e.frame == nil {
		return nil
	}
	return e.frame.prefix
}
func (f *currentKFMAcquisition) stopped(cause error) (*CurrentKFMSource, error) {
	prefix := &CurrentKFMSource{Path: f.key, root: f.output}
	if f.source != nil {
		*prefix = *f.source
		prefix.root = f.output
	}
	f.prefix = prefix
	err := &CurrentKFMAcquisitionError{cause: cause, frame: f}
	prefix.pending = err
	return prefix, err
}
func newCurrentKFMAcquisition(issuer *EffectIssuer, key string, flags uint32) *currentKFMAcquisition {
	request := newCurrentKFMName(issuer)
	return &currentKFMAcquisition{issuer: issuer, key: key, keyOwner: &request, flags: flags,
		phase: "KFM: intern request", local: new(CurrentKFMSlot), output: new(CurrentKFMSlot)}
}
func (f *currentKFMAcquisition) construct() error {
	if f.issuer == nil || f.issuer.next.Load() < 1 {
		return unsupportedCurrent("KFM Tool construction has no initialized process issuer")
	}
	f.phase = "KFM: create tool"
	f.raw = newCurrentKFMTool(f.issuer)
	f.phase = "KFM: retain local tool"
	if err := f.local.Set(CurrentKFMReference{tool: f.raw}); err != nil {
		return err
	}
	f.source = &CurrentKFMSource{Path: f.key}
	f.lower = &currentKFMLoadFrame{initialPath: f.key[:min(len(f.key), 259)]}
	return nil
}
func (f *currentKFMAcquisition) finish() (*CurrentKFMSource, error) {
	f.phase = "KFM: assign output"
	if err := f.output.Set(f.local.Borrow()); err != nil {
		return nil, err
	}
	f.phase = "KFM: release local tool"
	if err := f.local.Clear(); err != nil {
		return nil, err
	}
	if f.output.Borrow().IsNull() {
		return nil, nil
	}
	if f.source == nil {
		return nil, errors.New("KFM output lost its authored provenance")
	}
	result := *f.source
	result.root = f.output
	result.cacheKey = nil
	f.phase = "complete"
	return &result, nil
}

func (a *CurrentAssets) AcquireKFM(file string, flags uint32) (result *CurrentKFMSource, err error) {
	if a == nil || a.catalog == nil || a.issuer == nil {
		return nil, errors.New("uninitialized CURRENT KFM asset owner")
	}
	f := newCurrentKFMAcquisition(a.issuer, sourceCString(file), flags)
	f.assets = a
	defer func() {
		if err != nil {
			result, err = f.stopped(err)
		}
	}()
	if err = f.acquireKey(); err != nil {
		return nil, err
	}
	entry, hit := a.cachedKFM[f.key]
	if flags&1 != 0 {
		hit = false
	}
	if hit {
		f.phase = "KFM: return cached tool"
		if entry == nil || entry.root == nil {
			return nil, unsupportedCurrent("KFM cache entry has no actual payload slot")
		}
		f.source = entry
		if err = f.local.Set(entry.root.Borrow()); err != nil {
			return nil, err
		}
		f.phase = "KFM: release cache key"
		if err = f.keyOwner.release(); err != nil {
			return nil, err
		}
		a.kfmCacheHits++
	} else {
		if err = f.construct(); err != nil {
			return nil, err
		}
		if err = a.loadKFMFile(f); err != nil {
			return nil, err
		}
		if f.lower.code != 0 {
			return nil, nil
		}
		a.kfmSourceLoads++
		if flags&0x28 != 0 {
			if err = a.cacheKFM(f); err != nil {
				return nil, err
			}
		} else {
			f.phase = "KFM: release uncached key"
			if err = f.keyOwner.release(); err != nil {
				return nil, err
			}
		}
	}
	return f.finish()
}
func (a *CurrentAssets) cacheKFM(f *currentKFMAcquisition) error {
	f.phase = "KFM: prepare cache arguments"
	f.cacheArgument, f.cacheValue = new(CurrentKFMSlot), new(CurrentKFMSlot)
	if err := f.cacheArgument.Set(f.local.Borrow()); err != nil {
		return err
	}
	if err := f.cacheValue.Set(f.cacheArgument.Borrow()); err != nil {
		return err
	}
	old, found := a.cachedKFM[f.key]
	if found {
		if old == nil || old.root == nil {
			return unsupportedCurrent("KFM replacement cache entry has no payload owner")
		}
		f.cacheEntry = old.root
		f.cacheKey = old.cacheKey
		if f.cacheKey == nil || f.cacheKey.value != f.key {
			return unsupportedCurrent("KFM replacement cache entry lost its canonical key")
		}
	} else {
		f.cacheEntry = new(CurrentKFMSlot)
		f.cacheKey = new(currentKFMCacheKey)
	}

	f.phase = "KFM: store cache key"
	f.cacheKey.value = f.key
	f.cacheKey.retains = append(f.cacheKey.retains, f.keyOwner)
	f.phase = "KFM: store cache entry"
	if err := f.cacheEntry.Set(f.cacheValue.Borrow()); err != nil {
		return err
	}
	f.phase = "KF: release inner cache argument"
	if err := f.cacheValue.Clear(); err != nil {
		return err
	}
	cache := *f.source
	cache.root = f.cacheEntry
	cache.cacheKey = f.cacheKey
	if a.cachedKFM == nil {
		a.cachedKFM = make(map[string]*CurrentKFMSource)
	}
	a.cachedKFM[f.key] = &cache
	f.phase = "KFM: release cache argument"
	if err := f.cacheArgument.Clear(); err != nil {
		return err
	}
	return nil
}

func (a *CurrentAssets) ReleaseCachedKFM(file string) error {
	if a == nil {
		return errors.New("uninitialized CURRENT KFM asset owner")
	}
	key := sourceCString(file)
	entry, found := a.cachedKFM[key]
	if !found {
		return nil
	}
	if entry == nil || entry.root == nil {
		return unsupportedCurrent("KFM cache entry has no actual payload owner")
	}
	if err := entry.root.Clear(); err != nil {
		return err
	}
	return nil
}

func (a *CurrentAssets) loadKFMFile(f *currentKFMAcquisition) error {
	l := f.lower
	f.phase = "KFM: open NiFile"
	reader, opened, err := a.issuer.openCurrentSourceFile(a.catalog, l.initialPath)
	l.reader, l.opened = reader, opened
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return f.knownLoadFailure(0x0d)
		}
		return err
	}
	if reader == nil {
		return f.knownLoadFailure(0x0d)
	}

	f.phase = "KFM: retain file data"
	l.data, err = readSourceFile(reader, opened.Size)
	if err != nil {
		return err
	}
	if int64(len(l.data)) != opened.Size {
		return io.ErrUnexpectedEOF
	}
	l.reference = AssetRef{Source: opened, SHA256: fmt.Sprintf("%x", sha256.Sum256(l.data))}
	f.source.Reference, f.source.sourceData = l.reference, l.data
	loadErr := f.loadBytes()
	if loadErr != nil && (!l.codeKnown || l.code == 0) {
		return loadErr
	}
	f.phase = "KFM: close NiFile"
	if l.text != nil {
		f.phase = "KFM: close text file"
	}
	if err = reader.Close(); err != nil {
		return err
	}
	l.closed = true
	if loadErr != nil {
		return f.knownLoadFailure(l.code)
	}
	l.code, l.codeKnown = 0, true
	return nil
}

func (f *currentKFMAcquisition) knownLoadFailure(code uint32) error {
	f.lower.code, f.lower.codeKnown = code, true

	var message string
	switch code {
	case 0x0d:
		message = "A file I/O error occurred."
	case 0x0e:
		message = "The file is not in the correct format."
	case 0x0f:
		message = "The file does not have a compatible version number."
	case 0x10:
		message = "The file does not match the platform's endianness."
	default:
		return unsupportedCurrent("KFM lower error code %#x has no qualified mapper", code)
	}
	f.diagnostic = currentKFMString{value: fmt.Sprintf("Failed loading file %s. Error message: %s", f.key, message), present: true}
	f.phase = "KFM: report loader error"
	if f.assets == nil || f.assets.resourceLog == nil {
		return unsupportedCurrent("KFM: error handler unavailable for loader status %#x", code)
	}
	if err := f.assets.resourceLog(CurrentResourceFailure{
		File: f.key, Code: code, Reference: f.lower.reference, Message: "RESMGR: " + f.diagnostic.value + "\n",
	}); err != nil {
		return err
	}
	f.assets.kfmLoadFailures++
	f.phase = "KFM: release failed request"
	if err := f.keyOwner.release(); err != nil {
		return err
	}
	f.phase = "KFM: return NULL"
	if err := f.output.Clear(); err != nil {
		return err
	}
	if err := f.diagnostic.release(); err != nil {
		return err
	}
	f.phase = "KFM: release failed tool"
	return f.local.Clear()
}

func (f *currentKFMAcquisition) loadBytes() error {
	l, p := f.lower, f.local.Borrow().tool
	f.phase = "KFM: read header"

	end := bytes.IndexByte(l.data, '\n')
	if end < 0 || end >= 255 {
		return unsupportedCurrent("KFM header read has no qualified complete256-byte prefix")
	}
	envelope, err := readKFMEnvelopeHeader(l.data)
	if err != nil {
		f.phase = "KFM: select format and version"

		header := string(l.data[:end])
		if !strings.HasPrefix(header, ";Gamebryo KFM File Version ") && !strings.HasPrefix(header, ";AnImmerse Version ") {
			l.code, l.codeKnown = 0x0f, true
		}
		return unsupportedCurrent("KFM physical header/version receiver: %v", err)
	}
	f.phase = "KFM: set base path"
	at := strings.LastIndexByte(l.initialPath, '\\')
	if err = p.setBasePath(l.initialPath[:at+1], at >= 0); err != nil {
		return err
	}
	if envelope.version == "1.0" {
		f.phase = "KFM: read text"
		text := &currentKFMTextFrame{tool: p, metadata: &KFMManager{Version: "1.0"},
			data: l.data, offset: len(l.data) - len(envelope.reader.data)}
		l.text = text
		manager, err := text.decode()
		f.phase = text.phase
		if err != nil {
			var format *currentKFMTextFormatError
			if errors.As(err, &format) {
				l.code, l.codeKnown = 0x0e, true
			}
			return err
		}
		manager.AssetRef = l.reference
		p.definition, p.loaded = manager, true
		f.source.Manager = manager
		l.code, l.codeKnown = 0, true
		return nil
	}
	switch envelope.version {
	case "2.0.0.0b":
		f.phase = "KFM: read endian flag"

		if err := envelope.readByteOrder(); err != nil {
			return err
		}
	case "1.2.4b":

		f.phase = "KFM: set legacy byte order"
	default:
		f.phase = "KFM: read legacy binary"
		return unsupportedCurrent("KFM physical legacy binary source order is not qualified")
	}
	binary := &currentKFMBinaryFrame{tool: p}
	l.binary, p.load = binary, binary
	f.phase = "KFM: read binary"
	manager, err := decodeKFMBinary(l.data, envelope, binary)
	if err != nil {
		f.phase = binary.phase
		return err
	}
	manager.AssetRef = l.reference
	p.definition, p.loaded, p.load = manager, true, nil
	f.source.Manager = manager
	return nil
}

func (p *EffectIssuer) LoadKFMSourceBytes(data []byte, path string) (result *CurrentKFMSource, err error) {
	if p == nil || p.next.Load() < 1 {
		return nil, errors.New("KFM construction has no initialized process issuer")
	}
	f := newCurrentKFMAcquisition(p, sourceCString(path), 0)
	defer func() {
		if err != nil {
			result, err = f.stopped(err)
		}
	}()
	if err = f.acquireKey(); err != nil {
		return nil, err
	}
	if err = f.construct(); err != nil {
		return nil, err
	}
	f.lower.data = data
	f.lower.reference = AssetRef{SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	f.source.Reference, f.source.sourceData = f.lower.reference, data
	if err = f.loadBytes(); err != nil {
		return nil, err
	}
	f.lower.code, f.lower.codeKnown = 0, true
	if err = f.keyOwner.release(); err != nil {
		return nil, err
	}
	return f.finish()
}

func (f *currentKFMAcquisition) acquireKey() error {
	if err := f.keyOwner.loadInterned(f.issuer.currentNames(), f.key, true); err != nil {
		return err
	}
	f.key = f.keyOwner.value
	return nil
}
