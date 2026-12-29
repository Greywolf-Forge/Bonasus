// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

type currentSourceStream struct {
	modelUse           modelUse
	hostInitialization currentHostControllerInitialization
	sequenceXYZ        currentXYZBank
	sequenceXYZSeeded  bool
	sequenceWire       *KFFile
	linkComplete       bool
	avRoots            []currentSourceRootSlot
	avRootLoad         int
	avRootsRead        bool
	avCallerTemp       CurrentAVSlot
	kfCallerTemp       CurrentControllerSequenceSlot
	kfSource           bool
	imageSource        bool
	kfAfterFooter      bool
	issuer             *EffectIssuer
	assets             *CurrentAssets
	version            uint32
	records            []currentSourceRecord
	loadIndex          int
	inline             bool
	inlineHighWater    int
	inlineFactory      func(int, string) error
	palette            *currentSourceTexturePalette
	search             *currentSourceSearchPath
	filename           string
	closed             bool
	destroyed          bool

	saveWriter       io.Writer
	saveIDs          map[currentSourceRootReference]uint16
	saveRegisterTemp currentSourceRootSlot
	saveTablePending bool
	saveReserve      *currentSourceSaveReserve

	legacyControllerFlags        uint16
	legacyControllerFlagsWritten bool

	legacyParticleCall *currentLegacyParticleCall
	legacyModifierLink *currentLegacyModifierLink
	legacyVisLink      *currentLegacyVisLink
	cameraLink         *currentSourceCameraLink

	textureLoad         *currentSourceTexture
	postLinkExtra       *currentLegacyExtraFrame
	postLinkShader      *CurrentGeometryShader
	postLinkRuntime     *currentSourceRuntimePostLinkFrame
	collisionVolumeLoad *currentCollisionVolumeLoad
}

type currentSourceRecord struct {
	skin             *currentSkinState
	skinData         *currentSkinData
	skinPartition    *currentSkinPartition
	legacyModifier   *currentLegacyParticleModifier
	particleModifier CurrentParticleModifierReference
	particleCollider CurrentParticleColliderReference
	particleData     CurrentParticleDataReference
	geometryData     *CurrentGeometryData
	rangeLOD         *currentRangeLODData
	collision        *currentCollisionData
	scalar           *currentScalarInterpolator
	blend            *currentBlend
	keyData          *currentKeyData
	controller       *currentTimeController
	interpolator     *currentTransformInterpolator
	point3           *currentPoint3Interpolator
	uvData           *currentUVData
	transformData    *currentTransformData
	morphData        *currentMorphData
	compactData      *currentCompactData
	compactBasis     *currentCompactBasis
	sequence         *currentControllerSequence
	stringPalette    *currentStringPalette
	avPalette        *currentPhysicalAVPalette
	avPaletteLoad    *currentAVPaletteLoad
	kind             string
	av               *plotCurrentAV
	avOwned          bool
	texture          *currentSourceTexture
	textureLink      *currentSourceTextureLink
	pixels           *CurrentPixelData
	extra            *CurrentExtraData
	palette          *CurrentPixelPalette
	texturing        *NIFTexturingPropertyRaw
	property         *currentPropertyLifetime
	textureCount     uint32
	textureCountRead bool
	pixelRef         int32
	pixelRefRead     bool
	paletteRef       int32
	paletteRefRead   bool
	lodDataRef       int32
	lodDataRead      bool
	lodLinked        bool
	meshNodeRef      int32
	meshNodeRead     bool
	extraRefs        []int32
	controllerRef    int32
	baseRead         bool
	loaded           bool
	linked           bool

	legacyEmitterData *currentLegacyEmitterData
	legacyEmitterLink *currentLegacyEmitterLink

	objectNETPostLinked bool
}

func (s *currentSourceStream) initialize(issuer *EffectIssuer) error {
	if s == nil || issuer == nil {
		return errors.New("SOURCE stream construction requires its process issuer")
	}
	if s.issuer != nil {
		return errors.New("SOURCE stream was already constructed")
	}
	s.issuer, s.closed = issuer, true
	if err := setCurrentSourceTexturePalette(&s.palette, issuer.currentSourcePalette); err != nil {
		return err
	}
	s.search = newCurrentSourceSearchPath()
	return nil
}

func newCurrentSourceStreamOwner(issuer *EffectIssuer) (*currentSourceStream, error) {
	if issuer == nil {
		return nil, errors.New("SOURCE stream construction requires its process issuer")
	}
	if issuer.sourceInitializationIssue != nil {
		return nil, issuer.sourceInitializationIssue
	}
	s := new(currentSourceStream)
	return s, s.initialize(issuer)
}

func newCurrentSourceStream(issuer *EffectIssuer, assets *CurrentAssets, header NIFContainerHeader) (*currentSourceStream, error) {
	s, err := newCurrentSourceStreamOwner(issuer)
	if err != nil {
		return s, err
	}
	return s, s.beginLoad(assets, header)
}

func (s *currentSourceStream) setFilename(filename string) error {
	if s == nil || s.destroyed || s.search == nil {
		return errors.New("SOURCE filename requires a constructed stream")
	}
	filename = sourceCString(filename)
	s.filename = filename[:min(len(filename), 259)]
	return s.search.setReference(s.filename)
}

func (s *currentSourceStream) destroySourceStream() error {
	if s == nil || s.destroyed {
		return nil
	}
	if !s.closed {
		return errors.New("SOURCE stream destruction requires table cleanup")
	}
	if err := s.clearSourceFooter(); err != nil {
		return err
	}
	if err := setCurrentSourceTexturePalette(&s.palette, nil); err != nil {
		return err
	}
	if s.search != nil && !s.search.destroyed {
		if err := s.search.destroy(); err != nil {
			return err
		}
	}
	s.destroyed = true
	return nil
}

func (s *currentSourceStream) beginLoad(assets *CurrentAssets, header NIFContainerHeader) error {
	return s.beginLoadOperation(assets, header, false)
}

func (s *currentSourceStream) beginLoadOperation(assets *CurrentAssets, header NIFContainerHeader, clearFooter bool) error {
	if s == nil || s.issuer == nil {
		return errors.New("SOURCE stream requires its physical process issuer")
	}
	issuer := s.issuer
	if s.destroyed || s.search == nil || s.search.destroyed {
		return errors.New("SOURCE new Load requires a live constructed stream")
	}
	if s.textureLoad != nil {
		return unsupportedCurrent("SOURCE new Load cannot overwrite an interrupted texture Load frame")
	}
	if !s.closed || (!clearFooter && len(s.avRoots) != 0) {
		return errors.New("SOURCE new Load requires the preceding table and footer to be cleared")
	}
	if issuer.defaultPropertiesIssue != nil {
		return issuer.defaultPropertiesIssue
	}
	if !issuer.defaultPropertiesReady {
		return unsupportedCurrent("SOURCE process property initializers have not run")
	}
	if assets != nil && assets.issuer != issuer {
		return errors.New("SOURCE stream and asset manager belong to different processes")
	}
	capacity := len(header.RecordTypeIndices)
	if clearFooter && header.RecordCount > 65535 {
		return unsupportedCurrent("SOURCE memory reserve requires unqualified DWORD-to-WORD count truncation")
	}
	if clearFooter {
		capacity = int(header.RecordCount)
	}
	if header.HasInlineRecordTypes {

		if header.RecordCount > 65535 {
			return unsupportedCurrent("SOURCE inline reserve requires the unqualified DWORD-to-WORD count truncation")
		}
		capacity = int(header.RecordCount)
	}
	s.assets, s.version = assets, header.VersionCode
	s.hostInitialization = issuer.hostControllerInitializationValue()
	s.records = make([]currentSourceRecord, capacity)
	s.inline, s.inlineHighWater, s.inlineFactory = header.HasInlineRecordTypes, 0, nil
	s.loadIndex = -1
	if s.inline {
		s.loadIndex = 0
	}
	s.avRootLoad, s.avRootsRead, s.linkComplete = 0, false, false
	s.sequenceWire, s.sequenceXYZ, s.sequenceXYZSeeded = nil, nil, false
	s.closed = false
	if clearFooter {
		return s.clearSourceFooter()
	}
	return nil
}

func (s *currentSourceStream) construct(record int, kind string) error {
	r := &s.records[record]
	r.kind, r.pixelRef, r.paletteRef, r.controllerRef = kind, -1, -1, -1
	if s.imageSource && !isCurrentNIFImageRecord(kind) {
		return unsupportedCurrent("SOURCE NIF image factory %s has no qualified image receiver", kind)
	}
	if s.kfSource && !isCurrentKFSourceKind(kind, s.version) {
		return unsupportedCurrent("SOURCE KF factory %s has no qualified physical receiver", kind)
	}
	if kind == "NiRangeLODData" {
		return s.constructRangeLOD(record)
	}
	if kind == "NiCollisionData" {
		return s.constructCollisionData(record)
	}
	if kind == "NiCollisionObject" {
		return unsupportedCurrent("SOURCE collision factory NiCollisionObject has no qualified concrete registry receiver")
	}
	if kind == "NiDefaultAVObjectPalette" {
		return s.constructAVPalette(record)
	}
	if isCurrentPhysicalSequenceKind(kind, s.version) {
		return s.constructSequence(record, kind)
	}
	if isCurrentSkinKind(kind) {
		return s.constructSkin(record, kind)
	}
	if kind == "NiPSysEmitterCtlrData" {
		return s.constructLegacyEmitterData(record)
	}
	if physical := currentSourceKeyDataKind(kind, s.version); isCurrentPhysicalKeyDataKind(physical) {
		return s.constructKeyData(record, physical)
	}
	if isCurrentPhysicalAnimationKind(kind) {
		return s.constructAnimation(record, kind)
	}
	if isCurrentExtraKind(kind) {
		e, err := newCurrentExtraData(kind)
		if err != nil {
			return err
		}
		e.record = record
		e.current.process = s.issuer
		e.current.payloadName = currentNameOwner{manager: s.issuer.currentNames()}
		if err := retainCurrentExtra(e); err != nil {
			return err
		}
		r.extra = e
		if err := retainCurrentExtra(e); err != nil {
			return err
		}
		return releaseCurrentExtra(e)
	}
	if isCurrentLegacyParticleModifierKind(kind) {
		return s.constructLegacyParticleModifier(record, kind)
	}
	if currentParticleModifierKind(kind) {
		modifier, err := newCurrentParticleModifier(kind)
		if err != nil {
			return err
		}
		if kind == "NiPSysRotationModifier" {
			axis, err := s.issuer.readCurrentProcessPlaneNormal()
			if err != nil {
				return err
			}
			modifier.object.rotationConstructorAxis = axis
			modifier.object.rotationConstructorAxisPresent = true
		}
		if err := modifier.Retain(); err != nil {
			return err
		}
		r.particleModifier = modifier
		if err := modifier.Retain(); err != nil {
			return err
		}
		return modifier.Release()
	}
	switch kind {
	case "NiPSysPlanarCollider":
		collider := newCurrentParticleCollider()
		if err := collider.Retain(); err != nil {
			return err
		}
		r.particleCollider = collider
		if err := collider.Retain(); err != nil {
			return err
		}
		return collider.Release()
	case "NiPSysData", "NiMeshPSysData":
		if s.issuer == nil {
			return errors.New("SOURCE ParticleData constructor has no process issuer")
		}
		data, err := newCurrentParticleData(kind, s.issuer, s.assets)
		if err != nil {
			return err
		}
		if err := data.Retain(); err != nil {
			return err
		}
		r.particleData = data
		if err := data.Retain(); err != nil {
			return err
		}
		return data.Release()
	case "NiParticlesData", "NiAutoNormalParticlesData", "NiRotatingParticlesData", "NiParticleMeshesData":
		if !currentLegacyParticleVersion(s.version) {
			return unsupportedCurrent("SOURCE old ParticleData version %#x is not qualified", s.version)
		}
		return s.constructGeometryData(record, kind)
	case "NiTriShapeData", "NiTriStripsData":
		return s.constructGeometryData(record, kind)
	case "NiTexturingProperty":
		p := newCurrentTexturingProperty()
		p.current.issuer = s.issuer
		p.current.nameOwner = currentNameOwner{manager: s.issuer.currentNames()}
		if err := retainCurrentTexturingProperty(p); err != nil {
			return err
		}
		r.texturing, r.property = p, p.current
		if err := retainCurrentTexturingProperty(p); err != nil {
			return err
		}
		return releaseCurrentTexturingProperty(p)
	case "NiZBufferProperty", "NiVertexColorProperty", "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiShadeProperty", "NiStencilProperty", "NiFogProperty":
		p, err := newCurrentPassiveProperty(kind)
		if err != nil {
			return err
		}
		p.issuer = s.issuer
		p.nameOwner = currentNameOwner{manager: s.issuer.currentNames()}
		if err := retainCurrentProperty(p); err != nil {
			return err
		}
		r.property = p
		if err := retainCurrentProperty(p); err != nil {
			return err
		}
		return releaseCurrentProperty(p)
	case "NiMaterialProperty", "NiAlphaProperty":
		p, err := newCurrentScalarProperty(s.issuer, kind)
		if err != nil {
			return err
		}
		p.issuer = s.issuer
		p.nameOwner = currentNameOwner{manager: s.issuer.currentNames()}
		if err := retainCurrentProperty(p); err != nil {
			return err
		}
		r.property = p
		if err := retainCurrentProperty(p); err != nil {
			return err
		}
		return releaseCurrentProperty(p)
	case "NiSourceTexture":
		t := s.issuer.constructCurrentSourceTexture(s.assets)
		t.references++
		if err := s.setTexture(record, t); err != nil {
			return err
		}
		return t.release()
	case "NiPixelData":
		p := newStreamCurrentPixelData()
		if err := p.Retain(); err != nil {
			return err
		}
		r.pixels = p
		if err := p.Retain(); err != nil {
			return err
		}
		return p.Release()
	case "NiPalette":
		p := newStreamCurrentPixelPalette(s.assets, s.issuer)
		if err := p.retain(); err != nil {
			return err
		}
		r.palette = p
		if err := p.retain(); err != nil {
			return err
		}
		return p.release()
	}
	return nil
}

func (s *currentSourceStream) setTexture(record int, value *currentSourceTexture) error {
	if record < 0 || record >= len(s.records) {
		return errors.New("SOURCE texture slot is outside its physical table")
	}
	r := &s.records[record]
	if r.texture == value {
		return nil
	}
	if r.texture != nil {
		if err := r.texture.release(); err != nil {
			return err
		}
	}
	r.texture = value
	if value != nil {
		value.references++
	}
	return nil
}

func (s *currentSourceStream) replaceTexture(value *currentSourceTexture) error {
	if value == nil {
		return s.setTexture(s.loadIndex, nil)
	}
	if value.retired {
		return errors.New("SOURCE replacement names a retired texture")
	}
	value.references++
	if err := s.setTexture(s.loadIndex, value); err != nil {
		return err
	}
	return value.release()
}

func (s *currentSourceStream) textureForRecord(record int32) (CurrentSourceTextureReference, error) {
	if record == -1 {
		return CurrentSourceTextureReference{}, nil
	}
	if record < 0 || int(record) >= len(s.records) || s.records[record].kind != "NiSourceTexture" {
		return CurrentSourceTextureReference{}, fmt.Errorf("SOURCE texture reference %d has no typed record slot", record)
	}
	ref := CurrentSourceTextureReference{source: s.records[record].texture}
	if ref.IsNull() {
		return ref, nil
	}
	_, err := ref.live()
	return ref, err
}

func (s *currentSourceStream) pixelForRecord(record int32) (*CurrentPixelData, error) {
	if record == -1 {
		return nil, nil
	}
	if record < 0 || int(record) >= len(s.records) || s.records[record].kind != "NiPixelData" || s.records[record].pixels == nil {
		return nil, fmt.Errorf("SOURCE pixel reference %d has no typed record slot", record)
	}
	return s.records[record].pixels, s.records[record].pixels.valid()
}

func (s *currentSourceStream) paletteForRecord(record int32) (*CurrentPixelPalette, error) {
	if record == -1 {
		return nil, nil
	}
	if record < 0 || int(record) >= len(s.records) || s.records[record].kind != "NiPalette" || s.records[record].palette == nil {
		return nil, fmt.Errorf("SOURCE palette reference %d has no typed record slot", record)
	}
	return s.records[record].palette, s.records[record].palette.valid()
}

func (f *nifFields) sourceStep(step func() error) {
	if f.err == nil {
		f.err = step()
	}
}

func (f *nifFields) sourceBytes(n uint64, store func([]byte) error) []byte {
	if f.r.sourceStream == nil {
		return f.bytes(n)
	}
	if f.err != nil {
		return nil
	}
	available := n
	if available > uint64(f.r.cursor.remaining()) {
		available = uint64(f.r.cursor.remaining())
	}
	value, err := f.r.cursor.take(int(available))
	if err != nil {
		f.err = err
		return nil
	}
	value = append([]byte(nil), value...)
	storeErr := store(value)
	if available != n {
		f.err = errors.Join(io.ErrUnexpectedEOF, storeErr)
	} else {
		f.err = storeErr
	}
	return value
}

func (f *nifFields) sourceTextureName(t *currentSourceTexture) string {
	if t != nil {
		value := f.rawCStringAt(currentSourceTextureFilenameLocation{texture: t}, t.observeFilename)
		if f.err != nil {
			return ""
		}
		return value
	}

	n := int32(f.word())
	if f.err != nil || n <= 0 {
		return ""
	}
	value := f.sourceBytes(uint64(n), func([]byte) error { return nil })
	if f.err != nil {
		return ""
	}
	return string(value)
}

func (r *nifRecordReader) beginTextureLoad() (*currentSourceTexture, error) {
	if r.sourceStream == nil {
		return nil, nil
	}
	s := r.sourceStream
	if s.textureLoad != nil {
		return nil, unsupportedCurrent("SOURCE texture Load cannot replace its active original receiver")
	}
	entry := &s.records[r.sourceRecord]
	t := entry.texture
	if t == nil || t.retired {
		return nil, errors.New("SOURCE texture Load lacks its constructed receiver")
	}

	entry.baseRead = true
	for _, ref := range r.references {
		if strings.HasPrefix(ref.Role, "extra[") || ref.Role == "extra-next" {
			entry.extraRefs = append(entry.extraRefs, ref.Value)
		} else if ref.Role == "controller" {
			entry.controllerRef = ref.Value
		}
	}
	t.references++
	s.textureLoad = t
	return t, nil
}

func (r *nifRecordReader) textureLoadNullName(t *currentSourceTexture) error {
	if t == nil {
		return nil
	}

	if err := (currentSourceTextureFilenameLocation{texture: t}).write(nil); err != nil {
		return err
	}
	t.observeFilename(false)
	return nil
}

func (r *nifRecordReader) textureLoadMarker(t *currentSourceTexture, count uint32) error {
	if t == nil {
		return nil
	}
	e := &r.sourceStream.records[r.sourceRecord]
	e.textureCount, e.textureCountRead = count, true
	return nil
}

func (r *nifRecordReader) textureLoadPixelRef(t *currentSourceTexture, ref int32) error {
	if t == nil {
		return nil
	}
	e := &r.sourceStream.records[r.sourceRecord]
	e.pixelRef, e.pixelRefRead = ref, true
	return nil
}

func (r *nifRecordReader) textureLoadLookup(t *currentSourceTexture, external bool) error {
	if t == nil {
		return nil
	}
	s := r.sourceStream
	if t.filenameSet {
		backend, err := s.assets.sourceTextureBackend()
		if err != nil {
			return err
		}
		key, err := backend.SourceTexturePaletteKey(t.filename)
		if err != nil {
			return err
		}
		t.paletteKey, t.paletteKeySet = strings.Clone(shaderCString(key)), true
	}
	if external {
		return s.searchExternalTexture(t)
	}
	if !t.paletteKeySet {
		return nil
	}

	if s.palette != nil {
		found, err := s.palette.lookup(t.paletteKey)
		if err != nil {
			return err
		}
		if found != nil {
			return s.replaceTexture(found)
		}
	}

	if err := s.palette.insert(t.paletteKey, t); err != nil {
		return err
	}

	return s.issuer.insertCurrentSourceTexture(t.paletteKey, t)
}

func (r *nifRecordReader) finishTextureLoad(t *currentSourceTexture) error {
	if t == nil {
		return nil
	}
	s := r.sourceStream
	if s.textureLoad != t {
		return errors.New("SOURCE texture Load finish has a different or completed original receiver")
	}
	s.records[r.sourceRecord].loaded = true
	if err := t.release(); err != nil {
		return err
	}
	s.textureLoad = nil
	return nil
}

func (s *currentSourceStream) linkTexture(record int) error {
	e := &s.records[record]
	if e.linked {
		return nil
	}
	t, err := s.linkSourceTextureObjectNET(e)
	if err != nil {
		return err
	}
	if err := s.linkSourceTexturePixels(e, t); err != nil {
		return err
	}
	e.linked, e.textureLink = true, nil
	return nil
}

func (s *currentSourceStream) linkRecord(record int) error {
	if s.legacyParticleCall != nil {
		return s.legacyParticleCall
	}
	if s.legacyModifierLink != nil {
		return s.legacyModifierLink
	}
	e := &s.records[record]
	if e.legacyModifier != nil {
		return s.linkLegacyParticleModifier(record)
	}
	if e.extra != nil {
		return s.linkExtraRecord(record)
	}
	switch e.kind {
	case "NiCollisionData":
		return s.linkCollisionData(record)
	case "NiBlendBoolInterpolator", "NiBlendFloatInterpolator":
		if e.blend == nil || e.blend.life == nil || e.blend.life.terminal || e.blend.life.snapshot || !e.loaded {
			return errors.New("SOURCE Blend Link precedes complete physical Load")
		}
		e.linked = true
	case "NiPathInterpolator":
		return s.linkPathInterpolator(record)
	case "NiRangeLODData":
		if err := e.rangeLOD.physical(); err != nil {
			return err
		}
		if !e.rangeLOD.loaded {
			return errors.New("SOURCE RangeLODData Link before its Load")
		}
		e.linked = true
	case "NiParticleMeshesData":
		return s.linkLegacyParticleMeshesData(record)
	case "NiTriShapeData", "NiTriStripsData", "NiParticlesData", "NiAutoNormalParticlesData", "NiRotatingParticlesData":
		return s.linkGeometryData(record)
	case "NiZBufferProperty", "NiVertexColorProperty", "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiShadeProperty", "NiStencilProperty", "NiMaterialProperty", "NiAlphaProperty", "NiFogProperty":
		return s.linkPassiveProperty(record)
	case "NiSourceTexture":
		return s.linkTexture(record)
	case "NiPixelData":
		if !e.paletteRefRead {
			return errors.New("SOURCE pixel Link lacks its deferred palette reference")
		}
		p, err := s.paletteForRecord(e.paletteRef)
		if err != nil {
			return err
		}
		if err := e.pixels.setPalette(p); err != nil {
			return err
		}
		e.linked = true
	case "NiPSysEmitterCtlrData":
		if e.legacyEmitterData == nil || !e.legacyEmitterData.loaded {
			return errors.New("SOURCE EmitterData Link precedes complete Load")
		}
		e.linked = true
	case "NiUVData":
		e.linked = true
	case "NiPalette":
		e.linked = true
	}
	return nil
}

func (s *currentSourceStream) postLinkTextureRecord(record int) error {
	entry := &s.records[record]
	if entry.kind != "NiSourceTexture" {
		return nil
	}
	if !entry.linked || entry.texture == nil || entry.texture.retired {
		return errors.New("SOURCE texture PostLink lacks its live linked receiver")
	}
	preload, err := s.issuer.SourceTexturePreloadEnabled()
	if err != nil || !preload {
		return err
	}
	ref := CurrentSourceTextureReference{source: entry.texture}
	if entry.texture.filePreload == sourceFileNotFound {
		return s.preloadMissingFile(ref)
	}
	_, err = ref.Preload()
	return err
}

func (s *currentSourceStream) cleanup() error {
	if s != nil && (s.saveTablePending || !s.saveRegisterTemp.value.isNull() || s.saveReserve != nil) {
		return unsupportedCurrent("SOURCE cleanup cannot unwind an interrupted Register owner prefix")
	}
	if s != nil && s.collisionVolumeLoad != nil {
		return s.collisionVolumeLoad
	}
	if s != nil && s.textureLoad != nil {
		return unsupportedCurrent("SOURCE interrupted texture Load retains its original receiver; native unwind is unqualified")
	}
	if s == nil || s.closed {
		return nil
	}
	if s.cameraLink != nil {
		return s.cameraLink
	}
	if s.legacyParticleCall != nil {
		return s.legacyParticleCall
	}
	if s.legacyModifierLink != nil {
		return s.legacyModifierLink
	}
	if s.postLinkRuntime != nil {
		return s.postLinkRuntime
	}
	if s.legacyVisLink != nil {
		return s.legacyVisLink
	}
	if s.postLinkExtra != nil {
		return s.postLinkExtra
	}
	limit := len(s.records)
	if s.inline {
		limit = s.inlineHighWater
	}
	s.abandonLegacyExtras(limit)
	for i := 0; i < limit; i++ {
		r := &s.records[i]
		if err := s.cleanupAVRecord(i); err != nil {
			return err
		}
		if r.collision != nil {
			if err := r.collision.release(); err != nil {
				return err
			}
			r.collision = nil
		}
		if r.rangeLOD != nil {
			if err := r.rangeLOD.release(); err != nil {
				return err
			}
			r.rangeLOD = nil
		}
		if r.legacyModifier != nil {
			if err := r.legacyModifier.release(); err != nil {
				return err
			}
			r.legacyModifier = nil
		}
		if !r.particleModifier.IsNull() {
			if err := r.particleModifier.Release(); err != nil {
				return err
			}
			r.particleModifier = CurrentParticleModifierReference{}
		}
		if !r.particleCollider.IsNull() {
			if err := r.particleCollider.Release(); err != nil {
				return err
			}
			r.particleCollider = CurrentParticleColliderReference{}
		}
		if !r.particleData.IsNull() {
			if err := r.particleData.Release(); err != nil {
				return err
			}
			r.particleData = CurrentParticleDataReference{}
		}
		if err := s.cleanupGeometryData(i); err != nil {
			return err
		}
		if err := s.cleanupSkinRecord(i); err != nil {
			return err
		}
		if err := s.cleanupAVPalette(i); err != nil {
			return err
		}
		if err := s.cleanupSequence(i); err != nil {
			return err
		}
		if err := s.cleanupAnimation(i); err != nil {
			return err
		}
		if err := s.cleanupKeyData(i); err != nil {
			return err
		}
		if err := s.cleanupLegacyEmitterData(i); err != nil {
			return err
		}
		if r.extra != nil {
			if err := releaseCurrentExtra(r.extra); err != nil {
				return err
			}
			r.extra = nil
		}
		if r.property != nil {
			if err := releaseCurrentProperty(r.property); err != nil {
				return err
			}
			r.property, r.texturing = nil, nil
		}
		if r.texture != nil {
			if err := r.texture.release(); err != nil {
				return err
			}
			r.texture = nil
		}
		if r.pixels != nil {
			if err := r.pixels.Release(); err != nil {
				return err
			}
			r.pixels = nil
		}
		if r.palette != nil {
			if err := r.palette.release(); err != nil {
				return err
			}
			r.palette = nil
		}
	}
	s.inlineHighWater = 0
	s.inlineFactory = nil
	s.closed = true
	return nil
}
