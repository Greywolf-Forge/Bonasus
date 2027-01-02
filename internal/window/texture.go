//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "surface.h"
*/
import "C"

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unsafe"
	"weak"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/nap"
)

func (s *scene) compositeViewport(container nodeRef) {
	if s.err != nil {
		return
	}
	const premultipliedAlpha = 4
	var failure C.x5_win_error
	if C.x5_canvas_blend(s.w.native, unsafe.Pointer(container), premultipliedAlpha, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
	}
}

func (t cachedTexture) samplingTag(sampler string) string {
	if !t.hasDXTColor {
		return ""
	}
	return "uniform vec4 x5_color_" + sampler + ";\n"
}

func (t cachedTexture) bindSamplingTag(s *scene, material nodeRef, sampler string) {
	if !t.hasDXTColor {
		return
	}
	s.set(material, "set_shader_parameter", "x5_color_"+sampler, samplingMarker(t.coarseDXT))
}

func samplingMarker(block [8]byte) vec4 {
	var marker vec4
	for i := range marker {
		marker[i] = float32(binary.LittleEndian.Uint16(block[2*i:]))
	}
	return marker
}

type cachedTexture struct {
	lease         weak.Pointer[residentSourceTexture]
	coarseDXT     [8]byte
	hasDXTColor   bool
	levels        []*C.x5_texture
	ref           *C.x5_texture
	mipCount      uint32
	boundedLevels uint32
	info          SceneTexture
}

func (r *residentSourceTexture) cachedUpload(info SceneTexture) cachedTexture {
	return cachedTexture{lease: weak.Make(r), ref: r.native, levels: r.extra, mipCount: r.levels, info: info}
}

func (t cachedTexture) sameUpload(other cachedTexture) bool {
	return t.lease == other.lease && t.ref == other.ref && slices.Equal(t.levels, other.levels)
}

func (t cachedTexture) checkUpload() error {
	if t.lease == (weak.Pointer[residentSourceTexture]{}) {
		return nil
	}
	r := t.lease.Value()
	if !r.ShaderTextureObjectReady() || r.native == nil || r.native != t.ref || !slices.Equal(r.extra, t.levels) {
		return errors.New("retained material lost its GPU texture upload")
	}
	return nil
}

type textureCache struct {
	ordinary     OrdinaryLightingState
	samplerSRGB  [currentSamplerSRGBCapacity]CurrentSamplerSRGBState
	generation   uint64
	screenImages map[string]*nap.RestModel
	shaders      map[string]*C.x5_shader
	routes       map[string]*nap.RiverBody
	rivers       map[string]*nap.RiverBody
	tileModels   map[tileSourceKey]tileSource
	light        *preparedLight
	catalog      *assets.Catalog
	waterCatalog *assets.Catalog
	byPath       map[string]cachedTexture
	found        map[[2]string]string
	models       map[string]loadedGround
	cityIcons    nap.CityIconCache

	themeReadAhead, speakerReadAhead, cursorReadAhead *assetReadAhead

	shaderRequests uint64

	ordinarySamplers currentOrdinarySamplerProfile
}

func (c *textureCache) close() {
	c.ordinarySamplers.invalidate()
	c.invalidateCurrentSamplerSRGB()
	c.closeResources()
}

func (c *textureCache) closeResources() {
	c.themeReadAhead.close()
	c.speakerReadAhead.close()
	c.cursorReadAhead.close()
	c.themeReadAhead, c.speakerReadAhead, c.cursorReadAhead = nil, nil, nil
	c.ordinary = OrdinaryLightingState{}
	for _, s := range c.shaders {
		C.x5_shader_drop(s)
	}
	c.shaders = nil
	c.shaderRequests = 0
	c.light.close()
	c.light = nil
	for _, t := range c.byPath {
		C.x5_texture_drop(t.ref)
		for _, mip := range t.levels {
			C.x5_texture_drop(mip)
		}
	}
	c.byPath, c.found = nil, nil
	c.cityIcons = nap.CityIconCache{}
	c.models = nil
	c.screenImages = nil
	c.rivers = nil
	c.routes = nil
	c.tileModels = nil
	c.catalog = nil
	c.waterCatalog = nil
}

func (w *Window) SetImageSource(c *assets.Catalog) error {
	if err := w.requireNoNativeControls(); err != nil {
		return err
	}
	if err := w.requireNoLiveWaterMaterials(); err != nil {
		return err
	}
	if e := errors.Join(w.invalidateSourceStencil(), w.invalidateOrdinaryLightingOnly()); e != nil {
		return e
	}
	if w.textures.catalog != c {
		if err := w.clearCursors(); err != nil {
			return err
		}
	}
	w.CloseMenuScene()
	w.closeTextProbe()
	w.font.close()
	w.fontProfile = nil
	w.textures.closeResources()
	w.textures.generation++
	w.cinematic = nil
	w.buttonSkins = nil
	w.textures.tileModels = make(map[tileSourceKey]tileSource)
	w.textures.catalog = c
	w.textures.byPath = make(map[string]cachedTexture)
	w.textures.found = nil
	w.textures.models = make(map[string]loadedGround)
	return nil
}

type textureOpenMiss struct{ cause error }

func (e *textureOpenMiss) Error() string { return e.cause.Error() }
func (e *textureOpenMiss) Unwrap() error { return e.cause }

func (w *Window) findModelTexture(stream, token string) (cachedTexture, bool, error) {
	return w.findModelTextureStorage(stream, token, false)
}

func (w *Window) findModelTextureStorage(stream, token string, bounded bool) (cachedTexture, bool, error) {

	asked := [2]string{stream, token}
	if key, ok := w.textures.found[asked]; ok {
		_, live := w.textures.byPath[key]
		_, pyramid := w.textures.byPath[boundedMipPrefix+key]
		if live || bounded && pyramid {
			tex, err := w.readTextureSource(key, "", false, bounded)
			return tex, err == nil, err
		}
	}
	keys, err := nap.TextureReferences(stream, token)
	if err != nil {
		return cachedTexture{}, false, err
	}
	for _, key := range keys {
		tex, err := w.readTextureSource(key, "", false, bounded)
		if _, missing := err.(*textureOpenMiss); !missing {
			if err == nil {
				w.rememberModelTexture(asked, key)
			}
			return tex, err == nil, err
		}
	}
	if !w.extendedNAP {
		return cachedTexture{}, false, nil
	}
	key, err := nap.ExtendedTextureReference(w.textures.catalog, stream, token, w.reportModelIssue)
	if err != nil || key == "" {
		return cachedTexture{}, false, err
	}
	tex, err := w.readTextureSource(key, "", false, bounded)
	if err != nil {
		return cachedTexture{}, false, err
	}
	src, ok, err := w.textures.catalog.LookupSourceEntry(key)
	if err != nil {
		return cachedTexture{}, false, err
	}
	if !ok || tex.info.Path != src.Path || tex.info.Layer != src.Layer || tex.info.Archive != src.Archive {
		return cachedTexture{}, false, fmt.Errorf("repaired texture %q changed mounted source", key)
	}
	w.rememberModelTexture(asked, key)
	return tex, true, nil
}

func (w *Window) rememberModelTexture(asked [2]string, key string) {
	if w.textures.found == nil {
		w.textures.found = make(map[[2]string]string)
	}
	w.textures.found[asked] = key
}

func (w *Window) loadModelTexture(stream, token string) (cachedTexture, error) {
	return w.loadModelTextureStorage(stream, token, false)
}

func (w *Window) loadModelTextureStorage(stream, token string, bounded bool) (cachedTexture, error) {
	tex, found, err := w.findModelTextureStorage(stream, token, bounded)
	if err != nil || found {
		return tex, err
	}
	return w.missingModelTexture(stream, token)
}

func (w *Window) missingModelTexture(stream, token string) (cachedTexture, error) {
	if w.rendererIssuer == nil || !strings.EqualFold(path.Ext(stream), ".nif") || token == "" {
		return cachedTexture{}, fmt.Errorf("%s from %s: %w", token, stream, fs.ErrNotExist)
	}
	return w.missingTexture(stream, token)
}

func (w *Window) missingTexture(stream, token string) (cachedTexture, error) {
	key := "\x00missing:" + stream + "\x00" + token
	if tex, ok := w.textures.byPath[key]; ok {
		return tex, nil
	}
	var pixels *nap.CurrentPixelData
	var err error
	if stream == "" {
		pixels, err = w.rendererIssuer.MissingBitmapPixels(token)
	} else {
		pixels, err = w.rendererIssuer.MissingModelTexturePixels(stream, token)
	}
	if err != nil {
		return cachedTexture{}, fmt.Errorf("diagnostic texture %q: %w", token, err)
	}
	observed, err := pixels.Observe()
	if err != nil {
		return cachedTexture{}, err
	}
	upload, err := currentSourceTextureErrorUpload(observed.Value())
	if err != nil {
		return cachedTexture{}, err
	}
	ref, err := w.uploadNativeTexture(upload.width, upload.height, upload.nativeFormat, upload.levels, upload.payload)
	if err != nil {
		return cachedTexture{}, err
	}
	tex := cachedTexture{ref: ref, mipCount: upload.levels, info: SceneTexture{
		Path: token, ErrorTexture: true, Width: upload.width, Height: upload.height,
	}}
	w.textures.byPath[key] = tex
	return tex, nil
}

func (w *Window) sampledTexture(texture cachedTexture) (cachedTexture, error) {
	if texture.ref != nil {
		return texture, nil
	}
	unset, err := w.constantTexture("\x00unset sampler", [4]byte{0, 0, 0, 255})
	unset.info.UnsetSampler = true
	return unset, err
}

func (w *Window) constantTexture(key string, texel [4]byte) (cachedTexture, error) {
	if w == nil || w.textures.byPath == nil {
		return cachedTexture{}, &nap.UnsupportedCurrent{Operation: "unset sampler has no live texture cache"}
	}
	if tex, ok := w.textures.byPath[key]; ok {
		return tex, nil
	}
	ref, err := w.uploadNativeTexture(1, 1, godotSourceTextureRGBA8, 1, texel[:])
	if err != nil {
		return cachedTexture{}, err
	}
	tex := cachedTexture{ref: ref, mipCount: 1, info: SceneTexture{Width: 1, Height: 1}}
	w.textures.byPath[key] = tex
	return tex, nil
}

func (w *Window) loadModelBase(src loadedGround, sh *nap.RestShape) (cachedTexture, error) {
	if file := sh.TextureFiles[0]; file != "" {

		key := "\x00renamed:" + src.path + "\x00" + file
		if tex, ok := w.textures.byPath[key]; ok {
			return tex, nil
		}
		tex, found, err := w.findModelTexture(src.path, file)
		if err != nil || found {
			return tex, err
		}
		readStart := w.assetStart()
		data, header, local, aliasErr := renamedModelDDS(w.textures.catalog, src.nif.Source, file)
		if errors.Is(aliasErr, fs.ErrNotExist) {
			return w.missingModelTexture(src.path, file)
		}
		if aliasErr != nil {
			return cachedTexture{}, fmt.Errorf("verify local texture for %q: %w", file, aliasErr)
		}
		w.assetWork.Read.record(readStart, len(data))
		return w.cacheDDS2D(key, local, data, header, false, fmt.Sprintf("%x", sha256.Sum256(data)))
	}
	m, err := src.rig.ModelMap(sh.Texturing.Textures[0].SourceTexture)
	if err != nil {
		return cachedTexture{}, err
	}
	return w.loadModelMap(src.path, src.nif, m)
}

func (w *Window) loadModelMap(path string, nif nap.AssetRef, m nap.ModelMap) (cachedTexture, error) {
	if m.Source == nil {
		return cachedTexture{}, errors.New("missing model texture source")
	}
	if m.Source.External {
		return w.loadModelTexture(path, m.Source.File)
	}
	if m.Pixels == nil || nif.SHA256 == "" {
		return cachedTexture{}, errors.New("embedded texture lacks its pixels or containing NIF")
	}

	key := fmt.Sprintf("\x00nif:%s:%d", nif.SHA256, m.Index)
	if tex, ok := w.textures.byPath[key]; ok {
		return tex, nil
	}
	upload, err := modelPixelUpload(m.Source, *m.Pixels)
	if err != nil {
		return cachedTexture{}, fmt.Errorf("embedded %q: %w", m.Source.File, err)
	}
	format, levels, err := upload.nativeTransport(false)
	if err != nil {
		return cachedTexture{}, err
	}
	refs, err := w.uploadTextureParts(format, levels)
	if err != nil {
		return cachedTexture{}, err
	}
	info := nif.Source
	tex := cachedTexture{ref: refs[0], levels: refs[1:], mipCount: upload.levels,
		info: SceneTexture{Path: info.Path, Layer: info.Layer, Archive: info.Archive,
			SourceSHA256: nif.SHA256, Width: upload.width, Height: upload.height}}
	w.textures.byPath[key] = tex
	return tex, nil
}

const boundedMipPrefix = "\x00terrain-mips:"

func (w *Window) terrainTexture(name string) cachedTexture {
	if t, ok := w.textures.byPath[boundedMipPrefix+name]; ok {
		return t
	}
	return w.textures.byPath[name]
}

func (w *Window) loadTexture(name string) (cachedTexture, error) {
	return w.readTextureSource(name, "", false, true)
}
func (w *Window) loadSourceTexture(name string) (cachedTexture, error) {
	return w.readTexture(name, false)
}
func (w *Window) readTexture(name string, canvas bool) (cachedTexture, error) {
	return w.readEncodedTexture(name, "", canvas)
}
func (w *Window) readEncodedTexture(name, packed string, canvas bool) (cachedTexture, error) {
	return w.readTextureSource(name, packed, canvas, false)
}

func (w *Window) readTextureSource(name, packed string, canvas, bounded bool) (cachedTexture, error) {

	key := name
	if packed != "" {
		key += "\x00" + packed
	}
	if canvas {
		key = "canvas:" + key
	}

	t, ok := w.textures.byPath[key]
	if bounded && (!ok || len(t.levels) > 0) {
		t, ok = w.textures.byPath[boundedMipPrefix+key]
	}
	if ok {
		if w.measureAssets {
			w.assetWork.CacheHits++
		}
		return t, nil
	}
	if w.textures.catalog == nil {
		return cachedTexture{}, errors.New("GFC image has no active asset source")
	}
	readStart := w.assetStart()
	reader, src, err := w.textures.catalog.OpenMountedImage(name, packed)
	if errors.Is(err, fs.ErrNotExist) {
		return cachedTexture{}, &textureOpenMiss{err}
	}
	if err != nil {
		return cachedTexture{}, err
	}

	if canvas && strings.EqualFold(path.Ext(name), ".tga") {
		img, source, data, e := readCanvasTGA(reader, src)
		if e != nil {
			return cachedTexture{}, e
		}
		w.assetWork.Read.record(readStart, len(data))
		return w.cacheCanvasTGA(key, img, source, data)
	}
	if !canvas && nap.IsTextureImage(name) {
		return w.cacheTextureImage(key, reader, src)
	}
	data, h, err := nap.ReadDDS2D(reader, src.Size)
	if e := errors.Join(err, reader.Close()); e != nil {
		return cachedTexture{}, fmt.Errorf("%s (%s): %w", src.Path, src.Layer, e)
	}

	w.assetWork.Read.record(readStart, len(data))

	return w.cacheSampledDDS(key, src, data, h, canvas, bounded, fmt.Sprintf("%x", sha256.Sum256(data)))
}

var defaultTexturePreferences = nap.SourceTexturePreferences{PixelLayout: 6, AlphaFormat: 3, MipMapFormat: 2}

func (w *Window) cacheTextureImage(key string, reader io.ReadCloser, src assets.Source) (cachedTexture, error) {
	start := w.assetStart()
	hash := sha256.New()
	value, palette, err := nap.ReadTextureImage(io.TeeReader(reader, hash), src.Size, src.Path)
	if e := reader.Close(); err == nil {
		err = e
	}
	if errors.Is(err, fs.ErrNotExist) {
		return cachedTexture{}, &textureOpenMiss{err}
	}
	if err != nil {
		return cachedTexture{}, fmt.Errorf("%s (%s): %w", src.Path, src.Layer, err)
	}
	w.assetWork.Read.record(start, int(src.Size))
	upload, err := currentSourceTextureConvert(value, defaultTexturePreferences, palette, func() (bool, error) {
		if w.rendererIssuer == nil {
			return true, nil
		}
		return w.rendererIssuer.SourceTextureDefaultMipsEnabled()
	})
	if err != nil {
		return cachedTexture{}, fmt.Errorf("%s (%s): %w", src.Path, src.Layer, err)
	}
	format, levels, err := upload.nativeTransport(false)
	if err != nil {
		return cachedTexture{}, err
	}
	refs, err := w.uploadTextureParts(format, levels)
	if err != nil {
		return cachedTexture{}, err
	}
	t := cachedTexture{ref: refs[0], levels: refs[1:], mipCount: upload.levels, info: SceneTexture{Path: src.Path, Layer: src.Layer,
		Archive: src.Archive, SourceSHA256: fmt.Sprintf("%x", hash.Sum(nil)), Width: upload.width, Height: upload.height}}
	w.textures.byPath[key] = t
	return t, nil
}

func (w *Window) cacheDDS2D(key string, src assets.Source, data []byte, h nap.DDSHeader, canvas bool, digest string) (cachedTexture, error) {
	return w.cacheSampledDDS(key, src, data, h, canvas, false, digest)
}

func (w *Window) cacheSampledDDS(key string, src assets.Source, data []byte, h nap.DDSHeader, canvas, bounded bool, digest string) (cachedTexture, error) {
	var err error
	var ref *C.x5_texture
	var levels []*C.x5_texture
	mipCount := uint32(1)
	payload := h.Blocks(data)
	if canvas {
		payload = h.BaseBlocks(data)
	}
	if h.FourCC == "" {
		start := w.assetStart()
		rgba, decodeErr := h.DecodeRGBA(payload)
		if decodeErr != nil {
			return cachedTexture{}, decodeErr
		}
		w.assetWork.Convert.record(start, len(payload))
		payload = rgba
	}
	var boundedLevels uint32
	if canvas {
		ref, err = w.uploadDDS(h.Width, h.Height, h.FourCC, 1, payload)
	} else if bounded {
		mipCount = h.Levels()
		storage, physical, e := boundedMipStorage(h, payload)
		if e != nil {
			return cachedTexture{}, fmt.Errorf("bounded texture %s: %w", src.Path, e)
		}
		if physical != mipCount {
			boundedLevels = mipCount
			key = boundedMipPrefix + key
		}
		ref, err = w.uploadDDS(h.Width, h.Height, h.FourCC, physical, storage)
	} else {
		mipCount = h.Levels()
		ref, levels, err = w.uploadLevels(h, payload)
	}
	if err != nil {
		return cachedTexture{}, err
	}
	t := cachedTexture{ref: ref, levels: levels, mipCount: mipCount, boundedLevels: boundedLevels, info: SceneTexture{Path: src.Path, Layer: src.Layer, Archive: src.Archive, SourceSHA256: digest, Width: h.Width, Height: h.Height}}
	if !canvas {
		t.coarseDXT, t.hasDXTColor = h.CoarsestDXTColor(data)
	}
	w.textures.byPath[key] = t
	return t, nil
}

func (t SceneTexture) naturalImageSize() [2]int {
	if len(t.Region) == 4 {
		return [2]int{int(t.Region[2]), int(t.Region[3])}
	}
	return [2]int{int(t.Width), int(t.Height)}
}

func (s *scene) attachButtonArt(node nodeRef, spec string) (SceneTexture, error) {
	source, err := selectButtonArtSource(spec)
	if err != nil {
		return SceneTexture{}, err
	}
	if !source.Atlas {
		return s.attachBitmap(node, source.Path)
	}
	col, row := source.Column, source.Row
	if s.err != nil {
		return SceneTexture{}, s.err
	}
	t, e := s.w.readTexture(source.Path, true)
	if e != nil {
		return SceneTexture{}, e
	}
	const tile = 64
	if col*tile > uint64(t.info.Width) || row*tile > uint64(t.info.Height) {
		return SceneTexture{}, fmt.Errorf("cell (%d,%d) outside %s", col, row, source.Path)
	}
	var failure C.x5_win_error
	if node != nil && C.x5_texture_region(s.w.native, unsafe.Pointer(node), t.ref, C.int((col-1)*tile), C.int((row-1)*tile), tile, tile, &failure) == 0 {
		return SceneTexture{}, errors.New(C.GoString(&failure.text[0]))
	}
	info := t.info
	info.Region = []uint32{uint32(col-1) * tile, uint32(row-1) * tile, tile, tile}
	return info, nil
}

func (s *scene) attachBitmap(node nodeRef, filename string) (SceneTexture, error) {
	info, err := s.attachTexture(node, filename)
	var miss *textureOpenMiss
	if err == nil || !errors.As(err, &miss) || s.w.rendererIssuer == nil || !strings.EqualFold(path.Ext(filename), ".dds") {
		return info, err
	}
	t, e := s.w.missingTexture("", filename)
	if e != nil {
		return SceneTexture{}, errors.Join(err, e)
	}
	return s.bindTexture(node, t)
}

func (s *scene) attachTexture(node nodeRef, path string) (SceneTexture, error) {
	if s.err != nil {
		return SceneTexture{}, s.err
	}
	t, err := s.w.readTexture(path, true)
	if err != nil {
		return SceneTexture{}, fmt.Errorf("GFC image %q: %w", path, err)
	}
	return s.bindTexture(node, t)
}

func (s *scene) bindTexture(node nodeRef, t cachedTexture) (SceneTexture, error) {
	var failure C.x5_win_error
	if node != nil && C.x5_texture_bind(s.w.native, unsafe.Pointer(node), t.ref, &failure) == 0 {
		return SceneTexture{}, errors.New(C.GoString(&failure.text[0]))
	}
	return t.info, nil
}
