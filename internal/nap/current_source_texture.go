// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"reflect"
	"strings"
)

type SourceTexturePreferences struct {
	PixelLayout, AlphaFormat, MipMapFormat uint32
}

type CurrentSourceTextureReference struct{ source *currentSourceTexture }

type currentSourceTexture struct {
	nameOwner                  currentNameOwner
	nameReleaseDone            bool
	extras                     currentExtraList
	controller                 *currentTimeController
	controllerLinked           bool
	controllerReleaseDone      bool
	rawFilename                *currentRawCString
	filenameReleaseDone        bool
	owner                      *CurrentAssets
	pixels                     *CurrentPixelData
	pixelRetainPending         bool
	preferences                SourceTexturePreferences
	filename, paletteKey       string
	filenameSet, paletteKeySet bool
	filenamePending            bool
	static                     bool
	direct                     bool
	filePreload                sourceFilePreload
	deferredReference          *string
	currentTextureProcessLinks
	paletteRemoveDone bool
	pixelReleaseDone  bool
	resident          CurrentSourceTextureResident

	uninstalledResident CurrentSourceTextureResident
	references          uint32
	retired             bool
}

func (r CurrentSourceTextureReference) IsNull() bool { return r.source == nil }
func (r CurrentSourceTextureReference) live() (*currentSourceTexture, error) {
	if r.source == nil || r.source.retired {
		return nil, errors.New("CURRENT source texture reference has no live physical owner")
	}
	return r.source, nil
}

type CurrentSourceTextureSlot struct{ source *currentSourceTexture }

func (s *CurrentSourceTextureSlot) Borrow() CurrentSourceTextureReference {
	if s == nil {
		return CurrentSourceTextureReference{}
	}
	return CurrentSourceTextureReference{source: s.source}
}
func (s *CurrentSourceTextureSlot) Set(ref CurrentSourceTextureReference) error {
	if s == nil {
		return errors.New("nil CURRENT source texture owner slot")
	}
	if ref.source != nil {
		if _, err := ref.live(); err != nil {
			return err
		}
	}
	if s.source == ref.source {
		return nil
	}

	if s.source != nil {
		if err := s.source.release(); err != nil {
			return err
		}
	}
	s.source = ref.source
	if s.source != nil {
		s.source.references++
	}
	return nil
}
func (s *CurrentSourceTextureSlot) Clear() error {
	return s.Set(CurrentSourceTextureReference{})
}

func (t *currentSourceTexture) release() error {
	if t.retired {

		return t.destroy()
	}
	if t.references == 0 {
		return errors.New("CURRENT source texture has no owning reference")
	}
	t.references--
	if t.references == 0 {
		return t.destroy()
	}
	return nil
}
func (t *currentSourceTexture) dropPixels() error {
	if t.pixelRetainPending {
		return unsupportedCurrent("SOURCE texture PixelData store has no completed retain")
	}
	if t.pixels != nil {
		if err := t.pixels.Release(); err != nil {
			return err
		}
		t.pixels = nil
	}
	return nil
}

func (t *currentSourceTexture) destroy() error {
	if t == nil {
		return nil
	}
	t.retired = true
	if !t.paletteRemoveDone {
		if t.paletteKeySet {

			if err := t.processIssuer.removeCurrentSourceTexture(t.paletteKey, t); err != nil {
				return err
			}
		}
		t.paletteRemoveDone = true
	}

	if !t.filenameReleaseDone {
		if err := t.rawFilename.release(); err != nil {
			return err
		}
		t.filenameReleaseDone = true
	}
	if !t.pixelReleaseDone {
		if err := t.dropPixels(); err != nil {
			return err
		}
		t.pixelReleaseDone = true
	}
	if t.resident != nil {
		if err := t.releaseResident(t.resident, nil, "destroy"); err != nil {
			return err
		}
		t.resident = nil
	}
	if err := t.releaseUninstalledResident(); err != nil {
		return err
	}
	t.unregisterProcess()
	if !t.nameReleaseDone {
		if err := t.nameOwner.manager.replace(&t.nameOwner, currentNameLiteral("", false)); err != nil {
			return err
		}
		t.nameReleaseDone = true
	}
	if err := t.extras.releasePhysical(); err != nil {
		return err
	}
	if !t.controllerReleaseDone {
		if t.controller != nil {
			if !t.controllerLinked {
				return unsupportedCurrent("SOURCE texture controller lacks its owning store")
			}
			if err := t.controller.release(); err != nil {
				return err
			}
		}

		t.controllerReleaseDone = true
	}
	return nil
}

func (t *currentSourceTexture) releaseUninstalledResident() error {
	if t.uninstalledResident != nil {
		if err := t.releaseResident(t.uninstalledResident, nil, "uninstalled_cleanup"); err != nil {
			return err
		}
		t.uninstalledResident = nil
	}
	return nil
}

func (r CurrentSourceTextureReference) FinishRelease() error {
	if r.source == nil {
		return nil
	}
	if !r.source.retired || r.source.references != 0 {
		return errors.New("CURRENT source texture has not reached terminal release")
	}
	return r.source.destroy()
}

func (r CurrentSourceTextureReference) SetStatic(value bool) error {
	t, err := r.live()
	if err != nil {
		return err
	}
	t.static = value
	return nil
}

func (r CurrentSourceTextureReference) PixelData() (*CurrentPixelData, error) {
	t, err := r.live()
	if err != nil {
		return nil, err
	}
	return t.pixels, nil
}
func (r CurrentSourceTextureReference) DirectRender() (bool, error) {
	t, err := r.live()
	if err != nil {
		return false, err
	}
	return t.direct, nil
}

func (r CurrentSourceTextureReference) Resident() (CurrentSourceTextureResident, error) {
	t, err := r.live()
	if err != nil {
		return nil, err
	}
	return t.resident, nil
}

func (r CurrentSourceTextureReference) Preferences() (SourceTexturePreferences, error) {
	t, err := r.live()
	if err != nil {
		return SourceTexturePreferences{}, err
	}
	return t.preferences, nil
}

func (r CurrentSourceTextureReference) CreateRendererTexture(renderer CurrentSourceTextureRenderer) (bool, error) {
	t, err := r.live()
	if err != nil {
		return false, err
	}
	if renderer == nil {
		return false, unsupportedCurrent("direct source texture creation has no actual renderer")
	}
	if err := t.releaseUninstalledResident(); err != nil {
		return false, err
	}
	resident, accepted, err := renderer.CreateSourceTexture(r)
	if installErr := t.installResident(resident); installErr != nil {
		return false, errors.Join(err, installErr)
	}
	return accepted, err
}

func (r CurrentSourceTextureReference) UpdateRendererTexture(updater CurrentSourceTextureUpdater) (bool, error) {
	t, err := r.live()
	if err != nil {
		return false, err
	}
	if updater == nil {
		return false, unsupportedCurrent("source texture update has no actual transport")
	}
	if err := t.releaseUninstalledResident(); err != nil {
		return false, err
	}
	resident, accepted, err := updater.UpdateSourceTexture(r)
	if installErr := t.installResident(resident); installErr != nil {
		return false, errors.Join(err, installErr)
	}
	return accepted, err
}

func (t *currentSourceTexture) installResident(resident CurrentSourceTextureResident) error {
	if resident != nil {
		value := reflect.ValueOf(resident)
		if value.Kind() != reflect.Pointer || value.IsNil() {
			return errors.New("source residency must be a nonnil pointer to the actual backend allocation")
		}
	}
	if resident != t.resident {
		if t.resident != nil {
			if err := t.releaseResident(t.resident, resident, "install_old"); err != nil {

				if resident != nil {
					if cleanupErr := t.releaseResident(resident, nil, "install_failed_new_cleanup"); cleanupErr != nil {
						t.uninstalledResident = resident
						return errors.Join(err, cleanupErr)
					}
				}
				return err
			}
		}
		t.resident = resident
	}
	return nil
}

func (r CurrentSourceTextureReference) Preload() (bool, error) {
	t, err := r.live()
	if err != nil {
		return false, err
	}
	backend, err := t.owner.sourceTextureBackend()
	if err != nil {
		return false, err
	}
	renderer, err := backend.SourceTextureRenderer()
	if err != nil {
		return false, err
	}
	if renderer != nil {
		accepted, err := r.CreateRendererTexture(renderer)
		if err != nil || !accepted {
			return accepted, err
		}
	}

	backend, err = t.owner.sourceTextureBackend()
	if err != nil {
		return false, err
	}
	drop, err := backend.SourceTextureDropPixelsEnabled()
	if err != nil {
		return false, err
	}
	if drop && t.resident != nil && t.static {
		if err := t.dropPixels(); err != nil {
			return false, err
		}
	}
	return true, nil
}

func sourceTexturePreferences(key string, explicit *SourceTexturePreferences) (SourceTexturePreferences, error) {
	if explicit != nil {
		return *explicit, nil
	}
	if len(key) < 4 {
		return SourceTexturePreferences{}, unsupportedCurrent("source texture factory requires the four-byte suffix preceding the key terminator")
	}
	if strings.EqualFold(key[len(key)-4:], ".dds") {
		return SourceTexturePreferences{3, 3, 0}, nil
	}
	return SourceTexturePreferences{2, 2, 0}, nil
}

func (a *CurrentAssets) NewAnonymousSourceTexture(pixels *CurrentPixelData, preferences SourceTexturePreferences) (CurrentSourceTextureReference, error) {
	if a == nil || a.catalog == nil || a.issuer == nil || a.clock == nil {
		return CurrentSourceTextureReference{}, errors.New("uninitialized CURRENT asset owner")
	}

	if pixels != nil {
		if err := pixels.valid(); err != nil {
			return CurrentSourceTextureReference{}, err
		}
	}

	t := a.issuer.constructCurrentSourceTexture(a)
	t.preferences, t.pixels = preferences, pixels
	ref := CurrentSourceTextureReference{source: t}
	if pixels != nil {
		if err := pixels.Retain(); err != nil {
			return ref, err
		}
	}
	backend, err := a.sourceTextureBackend()
	if err != nil {
		return ref, err
	}
	preload, err := backend.SourceTexturePreloadEnabled()
	if err != nil {
		return ref, err
	}
	if preload {
		accepted, err := ref.Preload()
		if err != nil {
			return ref, err
		}
		if !accepted {
			if err := t.destroy(); err != nil {
				return ref, err
			}
			return CurrentSourceTextureReference{}, nil
		}
	}
	return ref, nil
}

func (a *CurrentAssets) AcquireSourceTexture(key string, pixels *CurrentPixelData, preferences *SourceTexturePreferences, flags uint32) (CurrentSourceTextureReference, error) {
	if a == nil || a.catalog == nil || a.issuer == nil || a.clock == nil {
		return CurrentSourceTextureReference{}, errors.New("uninitialized CURRENT asset owner")
	}
	key = shaderCString(key)
	texture, err := a.sourcePalette.lookup(key)
	if err != nil {
		return CurrentSourceTextureReference{}, err
	}
	if texture != nil {
		return CurrentSourceTextureReference{source: texture}, nil
	}
	if pixels == nil {
		return CurrentSourceTextureReference{}, nil
	}
	prefs, err := sourceTexturePreferences(key, preferences)
	if err != nil {
		return CurrentSourceTextureReference{}, err
	}
	ref, err := a.NewAnonymousSourceTexture(pixels, prefs)
	if err != nil || ref.IsNull() {
		return ref, err
	}
	t := ref.source

	if err := t.rawFilename.release(); err != nil {
		return ref, err
	}
	if err := t.storeConstructedFilename(key); err != nil {
		return ref, err
	}
	backend, err := a.sourceTextureBackend()
	if err != nil {
		return ref, err
	}
	paletteKey, err := backend.SourceTexturePaletteKey(key)
	if err != nil {
		return ref, err
	}
	t.paletteKey, t.paletteKeySet = strings.Clone(shaderCString(paletteKey)), true

	if err := a.issuer.insertCurrentSourceTexture(t.paletteKey, t); err != nil {
		return ref, err
	}
	if flags&1 != 0 {

		slot := new(CurrentSourceTextureSlot)
		_ = slot.Set(ref)
		a.retainedSourceTextures = append(a.retainedSourceTextures, slot)
	}
	return ref, nil
}

func (a *CurrentAssets) ReleaseSourceTextureRetentions() error {
	if a == nil {
		return nil
	}
	for len(a.retainedSourceTextures) != 0 {
		if err := a.retainedSourceTextures[0].Clear(); err != nil {
			return err
		}
		a.retainedSourceTextures[0] = nil
		a.retainedSourceTextures = a.retainedSourceTextures[1:]
	}
	a.retainedSourceTextures = nil
	return nil
}
