//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/platform"
)

type SourceTexturePolicy struct {
	Preload    func() (bool, error)
	DropPixels func() (bool, error)
	PaletteKey func(string) (string, error)
}

func (p *GeometryResidency) SetSourceTexturePolicy(policy SourceTexturePolicy) error {
	if err := p.check(); err != nil {
		return err
	}
	if policy.Preload == nil || policy.DropPixels == nil || policy.PaletteKey == nil {
		return &nap.UnsupportedCurrent{Operation: "source texture policy requires all actual host reads"}
	}
	p.sourceTexturePolicy = &policy
	return nil
}
func (p *GeometryResidency) SourceTexturePreloadEnabled() (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	if p.sourceTexturePolicy == nil {
		return false, &nap.UnsupportedCurrent{Operation: "source texture preload policy is unobserved"}
	}
	return p.sourceTexturePolicy.Preload()
}
func (p *GeometryResidency) SourceTextureDropPixelsEnabled() (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	if p.sourceTexturePolicy == nil {
		return false, &nap.UnsupportedCurrent{Operation: "source texture pixel-drop policy is unobserved"}
	}
	return p.sourceTexturePolicy.DropPixels()
}
func (p *GeometryResidency) SourceTexturePaletteKey(filename string) (string, error) {
	if err := p.check(); err != nil {
		return "", err
	}
	if p.sourceTexturePolicy == nil {
		return "", &nap.UnsupportedCurrent{Operation: "source texture search-path operation is unobserved"}
	}
	return p.sourceTexturePolicy.PaletteKey(filename)
}
func (p *GeometryResidency) SourceTextureRenderer() (nap.CurrentSourceTextureRenderer, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *GeometryResidency) CreatePixelPalette(_ *nap.CurrentPixelPalette) (nap.CurrentPixelPaletteResident, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	return nil, nil
}

func (p *GeometryResidency) PrepareCurrentSourceTexture(source nap.CurrentSourceTextureReference) (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	accepted, err := source.CreateRendererTexture(p)
	if err != nil || !accepted {
		return accepted, err
	}
	return source.UpdateRendererTexture(p)
}

type residentSourceTexture struct {
	pool           *GeometryResidency
	source         nap.CurrentSourceTextureReference
	filename       string
	sourceFaces    uint32
	native         *C.x5_texture
	extra          []*C.x5_texture
	pixels         *nap.CurrentPixelData
	palette        *nap.CurrentPixelPaletteObservation
	revision       uint64
	width, height  uint32
	levels         uint32
	rendererFormat uint32
	nativeFormat   int32
	errorTexture   bool
	ready          atomic.Bool
	released       atomic.Bool
	gpuReady       atomic.Bool
	gpuReferences  uint32
	drop           sourceTextureDrop
	pendingDrop    atomic.Pointer[sourceTextureDropContext]
}

func (r *residentSourceTexture) SourceTextureReady() bool { return r != nil && r.ready.Load() }

func (p *GeometryResidency) InspectSourceImage(source *nap.CurrentSourceTextureObservation) (levels uint32, errorTexture bool, err error) {
	r, err := p.currentSourceTextureLease(source)
	if err != nil {
		return 0, false, err
	}
	if _, err := p.sourceTextureNativeFormat(r); err != nil {
		return 0, false, err
	}
	return r.levels, r.errorTexture, nil
}

func (r *residentSourceTexture) SourceTexturePixelsCurrent(pixels *nap.CurrentPixelData) (bool, error) {
	if !r.SourceTextureReady() || r.released.Load() {
		return false, nil
	}
	if pixels == nil {
		return true, nil
	}
	return pixels.MatchesSourceTextureUpload(r.pixels, r.revision, r.palette)
}

func (p *GeometryResidency) PrepareCurrentDrawSourceTexture(source nap.CurrentSourceTextureReference) (bool, error) {
	return p.PrepareCurrentSourceTexture(source)
}

func (r *residentSourceTexture) ShaderTextureObjectReady() bool {
	return r != nil && r.gpuReady.Load()
}

func (r *residentSourceTexture) SourceTextureWidth() uint32  { return r.width }
func (r *residentSourceTexture) SourceTextureHeight() uint32 { return r.height }

func (r *residentSourceTexture) SourceTextureDimensions() (uint32, uint32, error) {
	if r == nil || r.released.Load() {
		return 0, 0, errors.New("source texture dimensions require an unreleased allocation")
	}
	if r.width == 0 || r.height == 0 {
		return 0, 0, errors.New("source texture allocation has no known positive extent")
	}
	return r.width, r.height, nil
}

func (p *GeometryResidency) BindSourceTextureReleaseTransport(transport nap.CurrentSourceTextureReleaseTransport) (func(), error) {
	if err := p.checkSourceTextureReleaseOwner(); err != nil {
		return nil, err
	}
	return p.sourceTextureRelease.bind(transport)
}

func (r *residentSourceTexture) ReleaseSourceTexture() error {
	if r == nil || r.released.Load() {
		return nil
	}
	if r.pool == nil {
		r.pendingDrop.Store(nil)
		return errors.New("source texture allocation has no renderer pool")
	}
	if err := r.pool.sourceTextureRelease.release(platform.ThreadID(), r, func() error {
		return r.pool.releaseSourceTextureResident(r, sourceDropDirect)
	}); err != nil {
		r.pendingDrop.Store(nil)
		return err
	}
	if !r.released.Load() {
		r.pendingDrop.Store(nil)
		return errors.New("source texture release transport did not complete the actual drop")
	}
	return nil
}

func (p *GeometryResidency) ReleaseSourceTextureResident(resident nap.CurrentSourceTextureResident) error {
	return p.releaseSourceTextureResident(resident, sourceDropReceiver)
}

func (p *GeometryResidency) releaseSourceTextureResident(resident nap.CurrentSourceTextureResident, path sourceTextureDropPath) error {
	r, ok := resident.(*residentSourceTexture)
	if p == nil || !ok || r == nil || r.pool != p {
		return errors.New("source texture release has a foreign actual allocation")
	}
	if r.released.Load() {
		return nil
	}
	if err := p.checkSourceTextureReleaseOwner(); err != nil {
		return err
	}
	r.dropSourceTextureOnOwner(path)
	return nil
}

func (r *residentSourceTexture) dropSourceTextureOnOwner(path sourceTextureDropPath) {
	if r.released.Load() {
		return
	}
	w := r.pool.w
	r.drop = sourceTextureDrop{references: r.gpuReferences, path: path, iterating: w.nativeIterating, drawing: w.drawRunning,
		context: r.sourceTextureDropContext(path)}
	r.ready.Store(false)
	r.released.Store(true)
	r.releaseGPUTextureOnOwner()
}

func (r *residentSourceTexture) releaseGPUTextureOnOwner() {
	r.gpuReferences--
	if r.gpuReferences != 0 {
		return
	}
	r.gpuReady.Store(false)
	if r.native != nil {
		C.x5_texture_drop(r.native)
		r.native = nil
	}
	for _, level := range r.extra {
		C.x5_texture_drop(level)
	}
	r.extra = nil
}

func (p *GeometryResidency) registerSourceTexture(r *residentSourceTexture) {
	leases := p.sourceTextureResidents
	if len(leases) == cap(leases) {
		leases = slices.DeleteFunc(leases, func(old *residentSourceTexture) bool {
			return old.pool == p && old.released.Load() && !old.ready.Load() &&
				old.gpuReferences == 0 && !old.gpuReady.Load() && old.native == nil && len(old.extra) == 0
		})

		leases = slices.Grow(leases, len(leases)/4+1)
	}
	p.sourceTextureResidents = append(leases, r)
}

func (p *GeometryResidency) checkSourceTextureReleaseOwner() error {
	if p == nil || p.sourceTextureRelease.threadID != platform.ThreadID() {
		return errors.New("source texture release is off its presentation owner thread")
	}
	return p.check()
}

func (p *GeometryResidency) CreateSourceTexture(source nap.CurrentSourceTextureReference) (nap.CurrentSourceTextureResident, bool, error) {
	if err := p.check(); err != nil {
		return nil, false, err
	}
	held, err := source.Resident()
	if err != nil {
		return nil, false, err
	}
	if held != nil {
		return held, true, nil
	}
	return p.UpdateSourceTexture(source)
}

func (p *GeometryResidency) UpdateSourceTexture(source nap.CurrentSourceTextureReference) (nap.CurrentSourceTextureResident, bool, error) {
	if err := p.check(); err != nil {
		return nil, false, err
	}
	held, err := source.Resident()
	if err != nil {
		return nil, false, err
	}
	var current *residentSourceTexture
	if held != nil {
		r, ok := held.(*residentSourceTexture)
		if !ok || r.source != source {
			return held, false, errors.New("source texture has a foreign actual resident")
		}
		if r.pool == p && !r.released.Load() && r.native != nil {
			current = r
		} else if r.SourceTextureReady() {
			return held, false, errors.New("source texture belongs to a different live renderer")
		}
	}
	actualPixels, err := source.PixelData()
	if err != nil {
		return held, false, err
	}

	if actualPixels == nil && current != nil && current.SourceTextureReady() {
		return current, true, nil
	}
	if current != nil && current.SourceTextureReady() {
		matches, err := current.SourceTexturePixelsCurrent(actualPixels)
		if err != nil {
			return held, false, err
		}
		if matches {
			return current, true, nil
		}
	}
	pixels, err := source.AcquireRendererPixelData()
	if err != nil {
		return held, false, err
	}
	errorTexture := pixels == nil
	if errorTexture {

		if held == nil && source.InactiveFilePreload() {
			return nil, false, nil
		}
		pixels, err = p.sourceTextureErrorPixels(source)
		if err != nil {
			return held, false, err
		}

	} else {
		defer pixels.Release()
	}
	observed, err := pixels.Observe()
	if err != nil {
		return held, false, err
	}
	if current != nil && current.SourceTextureReady() && current.pixels == actualPixels && current.revision == observed.UploadRevision() &&
		currentSourceTexturePaletteMatches(current.palette, observed.Palette()) {
		return current, true, nil
	}
	var staging []byte
	if current != nil {

		staging, p.updatePixels = p.updatePixels, nil
	}
	value := observed.ValueInto(staging)
	if current != nil {

		defer func() { p.updatePixels = value.Pixels[:0] }()
	}

	filename, err := source.Filename()
	if err != nil {
		return held, false, err
	}
	var upload currentSourceTextureUpload
	if errorTexture {

		upload, err = currentSourceTextureErrorUpload(value)
		if err != nil {
			return held, false, err
		}
	} else {
		preferences, readErr := source.Preferences()
		if readErr != nil {
			return held, false, readErr
		}
		upload, err = convertSourcePixels(value, preferences, sourcePaletteEntries(observed.Palette()), current != nil, func() (bool, error) {
			process, ownerErr := source.SourceTexturePolicyOwner()
			if ownerErr != nil {
				return false, ownerErr
			}
			return process.SourceTextureDefaultMipsEnabled()
		})
		if err != nil {
			return held, false, fmt.Errorf("source texture upload format=%d preferences(PixelLayout/AlphaFormat/MipMapFormat)=%d/%d/%d: %w",
				value.Format, preferences.PixelLayout, preferences.AlphaFormat, preferences.MipMapFormat, err)
		}
	}
	format, parts, err := upload.nativeTransport(current != nil && current.nativeFormat == godotSourceTextureRGBA8)
	if err != nil {
		return held, false, err
	}
	upload.nativeFormat = format
	if current != nil {
		if current.width != upload.width || current.height != upload.height ||
			current.levels != upload.levels || current.rendererFormat != upload.rendererFormat ||
			current.nativeFormat != upload.nativeFormat || len(parts) != 1+len(current.extra) {
			return current, false, &nap.UnsupportedCurrent{Operation: "source texture update changes its retained descriptor"}
		}

		current.ready.Store(false)
		current.gpuReady.Store(false)
		for i, part := range parts {
			native := current.native
			if i > 0 {
				native = current.extra[i-1]
			}
			var mips C.int32_t
			if part.levels > 1 {
				mips = 1
			}
			var failure C.x5_win_error
			start := p.w.assetStart()
			if C.x5_texture_update(p.w.native, native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.payload))), C.size_t(len(part.payload)), C.uint32_t(part.width), C.uint32_t(part.height), C.int32_t(upload.nativeFormat), mips, &failure) == 0 {
				return current, false, errors.New(C.GoString(&failure.text[0]))
			}
			p.w.assetWork.Submit.record(start, len(part.payload))
		}
		if _, err = p.sourceTextureNativeFormat(current); err != nil {
			return current, false, err
		}
		current.pixels, current.revision, current.errorTexture = actualPixels, observed.UploadRevision(), errorTexture
		current.filename, current.sourceFaces = filename, value.Faces
		current.palette = observed.Palette()
		current.gpuReady.Store(true)
		current.ready.Store(true)
		return current, true, nil
	}

	natives, err := p.w.uploadTextureParts(format, parts)
	if err != nil {
		return held, false, err
	}
	r := &residentSourceTexture{pool: p, source: source, filename: filename, sourceFaces: value.Faces, native: natives[0], extra: natives[1:], pixels: actualPixels,
		revision: observed.UploadRevision(), width: upload.width, height: upload.height,
		levels: upload.levels, rendererFormat: upload.rendererFormat, nativeFormat: upload.nativeFormat, errorTexture: errorTexture, gpuReferences: 1}
	p.registerSourceTexture(r)

	if _, err = p.sourceTextureNativeFormat(r); err != nil {
		return r, false, err
	}
	r.palette = observed.Palette()
	r.gpuReady.Store(true)
	r.ready.Store(true)
	return r, true, nil
}

func (w *Window) uploadTextureParts(format int32, parts []currentSourceTextureLevel) ([]*C.x5_texture, error) {
	natives := make([]*C.x5_texture, 0, len(parts))
	for _, part := range parts {
		native, err := w.uploadNativeTexture(part.width, part.height, format, part.levels, part.payload)
		if err != nil {
			for _, held := range natives {
				C.x5_texture_drop(held)
			}
			return nil, err
		}
		natives = append(natives, native)
	}
	return natives, nil
}

func (p *GeometryResidency) sourceTextureNativeFormat(r *residentSourceTexture) (int32, error) {
	if err := p.check(); err != nil {
		return 0, err
	}
	if r == nil || r.pool != p || r.native == nil {
		return 0, &nap.UnsupportedCurrent{Operation: "texture format requires its actual live resident"}
	}
	if len(r.extra) != 0 && uint32(len(r.extra)+1) != r.levels {
		return 0, &nap.UnsupportedCurrent{Operation: "source partial mip lease lost an authored allocation"}
	}
	wantWidth, wantHeight := r.width, r.height
	for i := 0; i <= len(r.extra); i++ {
		native := r.native
		if i > 0 {
			native = r.extra[i-1]
			wantWidth, wantHeight = max(1, wantWidth/2), max(1, wantHeight/2)
		}
		var width, height C.uint32_t
		var format C.int32_t
		var failure C.x5_win_error
		if C.x5_texture_info(p.w.native, native, &width, &height, &format, &failure) == 0 {
			return 0, errors.New(C.GoString(&failure.text[0]))
		}
		if uint32(width) != wantWidth || uint32(height) != wantHeight || int32(format) != r.nativeFormat {
			return 0, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("unqualified actual source texture level%d layout %dx%d format%d", i, width, height, format)}
		}
	}
	return r.nativeFormat, nil
}

func (p *GeometryResidency) CurrentSourceTextureFormat(observed *nap.CurrentSourceTextureObservation) (uint32, error) {
	if observed == nil {
		return 0, &nap.UnsupportedCurrent{Operation: "texture format query has no observed source"}
	}
	r, ok := observed.Resident().(*residentSourceTexture)
	if !ok || !r.SourceTextureReady() {
		return 0, &nap.UnsupportedCurrent{Operation: "cold or retired source requires its actual live renderer caller"}
	}
	if _, err := p.sourceTextureNativeFormat(r); err != nil {
		return 0, err
	}

	return r.rendererFormat, nil
}

func (p *GeometryResidency) currentSourceTextureNative(observed *nap.CurrentSourceTextureObservation) (*C.x5_texture, error) {
	r, err := p.currentSourceTextureLease(observed)
	if err != nil {
		return nil, err
	}
	if len(r.extra) != 0 {
		return nil, &nap.UnsupportedCurrent{Operation: "partial source texture requires its authored-level sampler"}
	}
	return r.native, nil
}

func (p *GeometryResidency) currentSourceTextureLease(observed *nap.CurrentSourceTextureObservation) (*residentSourceTexture, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if observed == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "native texture borrow has no observed source"}
	}
	r, ok := observed.Resident().(*residentSourceTexture)
	if !ok || !r.SourceTextureReady() || r.pool != p || r.native == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "native texture borrow requires its actual live renderer lease"}
	}
	if pixels := observed.PixelData(); pixels != nil && (!pixels.IsPixelData(r.pixels) || pixels.UploadRevision() != r.revision ||
		!currentSourceTexturePaletteMatches(r.palette, pixels.Palette())) {
		reportSourceUploadMismatch(observed, r)
		return nil, &nap.UnsupportedCurrent{Operation: "source texture publication has not reached the matching native upload"}
	}
	return r, nil
}

func reportSourceUploadMismatch(observed *nap.CurrentSourceTextureObservation, r *residentSourceTexture) {
	pixels := observed.PixelData()
	a, b := pixels.Palette(), r.palette
	name, known := observed.Filename()

	pcs := make([]uintptr, 32)
	n := runtime.Callers(2, pcs)
	for n == len(pcs) {
		pcs = make([]uintptr, 2*len(pcs))
		n = runtime.Callers(2, pcs)
	}
	frames := runtime.CallersFrames(pcs[:n])
	var stack strings.Builder
	for {
		frame, more := frames.Next()
		fmt.Fprintf(&stack, "%s:%d", frame.Function, frame.Line)
		if !more {
			break
		}
		stack.WriteString(" <- ")
	}
	fmt.Fprintf(os.Stderr, "X5_SOURCE_UPLOAD_MISMATCH source=%s uploadSource=%s resident=%p nameKnown=%t name=%q extent=%dx%d "+
		"samePixels=%t uploadHasPixels=%t publishedRevision=%d uploadRevision=%d "+
		"publishedPalette=%t uploadPalette=%t samePalette=%t publishedPaletteRevision=%d uploadPaletteRevision=%d paletteMatches=%t stack=%q\n",
		observed.DiagnosticIdentity(), r.source.DiagnosticIdentity(), r, known, name, r.width, r.height,
		pixels.IsPixelData(r.pixels), r.pixels != nil, pixels.UploadRevision(), r.revision,
		a != nil, b != nil, a.SamePalette(b), a.Revision(), b.Revision(), currentSourceTexturePaletteMatches(b, a), stack.String())
}

var _ nap.CurrentPixelPaletteRenderer = (*GeometryResidency)(nil)
var _ nap.CurrentSourceTextureBackend = (*GeometryResidency)(nil)
var _ nap.CurrentSourceTextureRenderer = (*GeometryResidency)(nil)
var _ nap.CurrentSourceTextureUpdater = (*GeometryResidency)(nil)
var _ nap.CurrentSourceTextureResident = (*residentSourceTexture)(nil)
