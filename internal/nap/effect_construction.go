// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

type EffectIdentity struct {
	issuer *EffectIssuer
	index  int32
}

func (id EffectIdentity) Index() int32 { return id.index }

type EffectIssuer struct {
	registeredShaders atomic.Pointer[currentEffectLibrary]
	alphaListPool     currentAlphaListPool
	nameManager       *currentNameManager

	retainedCacheRequests        []*currentKFMString
	cacheFreeCells               *currentAssetsCacheCell
	geometryDataIDReady          bool
	geometryStripsMu             sync.Mutex
	geometryStrips               CurrentTriStripsProcess
	normalTable                  atomic.Pointer[CurrentNormalTableVisitor]
	refusedController            atomic.Pointer[func(RefusedController, error)]
	geometryDataIDMu             sync.Mutex
	nextGeometryDataID           uint16
	hostControllerInitialization currentHostControllerInitialization
	clonePolicy                  currentNativeClonePolicy
	particleDataRetirement       func(CurrentParticleDataReference) error
	textureMu                    sync.Mutex
	textureHead, textureTail     CurrentTextureReference
	currentSourcePalette         *currentSourceTexturePalette
	sourceInitializationIssue    error
	paletteMu                    sync.Mutex
	paletteHead, paletteTail     *CurrentPixelPalette
	collisionVelocityInheritance uint8
	next                         atomic.Int32
	nextMaterial                 atomic.Uint32
	materialRetirement           func(*NIFMaterialPropertyRaw) error
	defaultProperties            [currentPropertySlotCount]currentPropertyPointerSlot
	defaultPropertiesReady       bool
	defaultPropertiesIssue       error
	profileMu                    sync.RWMutex
	profile                      EffectConstructionProfile
	texturePolicy                sourceTextureProcessPolicy
	textureErrors                sourceTextureErrorState
	sourceFiles                  currentSourceFilePolicy
	sourceNIF                    currentSourceNIFReader
	retirement                   func(CurrentEffectReference) error
	geometryRetirement           func(CurrentAVReference) error
	geometryDrawRetirement       func(CurrentGeometryDrawBorrow) error
	geometryDataRetirement       func(*CurrentGeometryData) error
	skinRetirement               func(CurrentSkinReference) error
	skinPartitionRetirement      func(CurrentSkinPartitionReference) error

	unpublishedMeshPartitions []*currentSkinPartition
}

func NewEffectIssuer() *EffectIssuer {
	p := new(EffectIssuer)
	p.alphaListPool.records = 2048
	p.nameManager = newCurrentNameManager(p)
	p.next.Store(1)
	p.geometryDataIDReady = true
	p.nextGeometryDataID = 1
	p.nextMaterial.Store(1)
	p.profile = initialEffectConstructionProfile()

	p.profile.MathPi = math.Float32frombits(0x40490fdb)
	p.texturePolicy.initialized, p.texturePolicy.preload = true, 1
	p.clonePolicy.suffix = 0x24
	p.initializeSourceTextureErrors()

	palette, err := newCurrentSourceTexturePalette(p, true)
	if err == nil {
		err = p.installSourceTexturePalette(palette)
	}
	p.sourceInitializationIssue = err
	if err == nil {
		p.sourceInitializationIssue = p.sourceNIF.stream.initialize(p)
		p.sourceNIF.stream.imageSource = true
	}
	p.defaultPropertiesIssue = p.initializeCurrentPropertyDefaults()
	return p
}

var processEffects = NewEffectIssuer()

func ProcessEffects() *EffectIssuer { return processEffects }

type DynamicEffectKind string

const (
	DynamicAmbientLight     DynamicEffectKind = "NiAmbientLight"
	DynamicDirectionalLight DynamicEffectKind = "NiDirectionalLight"
	DynamicPointLight       DynamicEffectKind = "NiPointLight"
	DynamicSpotLight        DynamicEffectKind = "NiSpotLight"
	DynamicTextureEffect    DynamicEffectKind = "NiTextureEffect"
)

func dynamicEffectKind(name string) (DynamicEffectKind, bool) {
	kind := DynamicEffectKind(name)
	switch kind {
	case DynamicAmbientLight, DynamicDirectionalLight, DynamicPointLight, DynamicSpotLight, DynamicTextureEffect:
		return kind, true
	}
	return "", false
}

func (p *EffectIssuer) constructAV(kind DynamicEffectKind) (*plotCurrentAV, error) {
	if _, ok := dynamicEffectKind(string(kind)); !ok {
		return nil, unsupportedCurrent("unknown DynamicEffect constructor %q", kind)
	}
	if p == nil {
		return nil, errors.New("DynamicEffect constructor has no process issuer")
	}
	profile := p.ConstructionProfile()
	n := newCurrentAV(profile)
	n.record, n.effectEnabled = &NIFRecordRange{Type: string(kind)}, true
	if kind == DynamicTextureEffect {
		n.texture = newCurrentTextureEffect(profile)
	}
	for {
		previous := p.next.Load()
		if previous < 1 {
			return nil, errors.New("uninitialized DynamicEffect issuer")
		}
		if previous == math.MaxInt32 {

			return nil, unsupportedCurrent("DynamicEffect positive int32 construction space exhausted")
		}
		if p.next.CompareAndSwap(previous, previous+1) {
			n.effectIdentity = EffectIdentity{issuer: p, index: previous + 1}
			initializeCurrentEffectLifetime(n)
			return n, nil
		}
	}
}

type CurrentRuntimeFactory = func(CurrentWorld) (CurrentRuntime, error)

type NativeCloneRuntime func(CurrentRuntime, CurrentWorld) (CurrentRuntime, error)

func (p *EffectIssuer) LoadSource(rig *Rig, clock *InlineTimeCache, factory CurrentRuntimeFactory) (*CurrentImport, error) {
	if rig == nil {
		return nil, errors.New("SOURCE construction requires a source rig")
	}
	return p.loadSourceBytes(rig.sourceData, rig.sourcePath, rig.billboards, clock, factory, CurrentSourceCallerDefault)
}

func (p *EffectIssuer) LoadSourceBytes(data []byte, path string, clock *InlineTimeCache, factory CurrentRuntimeFactory) (*CurrentImport, error) {
	return p.loadSourceBytes(data, path, false, clock, factory, CurrentSourceCallerDefault)
}

func (p *EffectIssuer) loadSourceBytes(data []byte, path string, billboards bool, clock *InlineTimeCache, factory CurrentRuntimeFactory, caller CurrentSourceCaller) (*CurrentImport, error) {
	return p.loadSourceBytesResolvedOwned(data, path, billboards, clock, factory, nil, nil, caller, nil, nil)
}

func (p *EffectIssuer) loadSourceBytesResolved(data []byte, path string, billboards bool, clock *InlineTimeCache, factory CurrentRuntimeFactory, resolve CurrentSourceRuntimeResolver) (*CurrentImport, error) {
	return p.loadSourceBytesResolvedOwned(data, path, billboards, clock, factory, resolve, nil, CurrentSourceCallerDefault, nil, nil)
}

func (p *EffectIssuer) loadSourceBytesResolvedOwned(data []byte, path string, billboards bool, clock *InlineTimeCache, factory CurrentRuntimeFactory, resolve CurrentSourceRuntimeResolver, assets *CurrentAssets, caller CurrentSourceCaller, beforeSourceOutput func(*CurrentImport) error, onStreamReturn func() error) (*CurrentImport, error) {
	return p.loadSourceBytesResolvedStream(data, path, billboards, clock, factory, resolve, assets, nil, caller, beforeSourceOutput, onStreamReturn)
}

func (p *EffectIssuer) loadSourceBytesResolvedStream(data []byte, path string, billboards bool, clock *InlineTimeCache, factory CurrentRuntimeFactory, resolve CurrentSourceRuntimeResolver, assets *CurrentAssets, stream *currentSourceStream, caller CurrentSourceCaller, beforeSourceOutput func(*CurrentImport) error, onStreamReturn func() error) (*CurrentImport, error) {
	if p == nil || p.next.Load() < 1 {
		return nil, errors.New("SOURCE construction has no initialized process issuer")
	}
	if stream != nil && stream.issuer != p {
		return nil, errors.New("SOURCE FILE stream belongs to a different process")
	}
	holdPrefix := func(cause error) (*CurrentImport, error) {
		if stream != nil {
			return nil, &CurrentSourceCleanupError{cause: cause, stream: stream}
		}
		return nil, cause
	}
	if len(data) == 0 {
		return holdPrefix(errors.New("SOURCE construction requires retained NIF bytes"))
	}
	header, err := decodeCurrentSourceHeader(data)
	if err != nil {
		return holdPrefix(err)
	}
	if !header.HasInlineRecordTypes && len(header.RecordTypeIndices) != int(header.RecordCount) {
		return holdPrefix(errors.New("SOURCE factory table has inconsistent record count"))
	}
	if stream == nil {
		stream, err = newCurrentSourceStream(p, assets, header)
	} else {
		err = stream.beginLoad(assets, header)
	}
	if err != nil {
		return holdPrefix(err)
	}
	fail := func(cause error) (*CurrentImport, error) {
		if stream.textureLoad != nil {
			return nil, &CurrentSourceCleanupError{cause: cause, stream: stream}
		}
		if stream.postLinkRuntime != nil {
			return nil, &CurrentSourceCleanupError{cause: cause, stream: stream}
		}
		if stream.postLinkExtra != nil {
			return nil, &CurrentSourceCleanupError{cause: cause, stream: stream}
		}
		if stream.postLinkShader != nil {

			return nil, &CurrentSourceCleanupError{cause: cause, stream: stream}
		}
		if err := stream.cleanup(); err != nil {
			return nil, &CurrentSourceCleanupError{cause: errors.Join(cause, err), stream: stream}
		}
		if err := stream.cleanupSourceRoots(); err != nil {
			return nil, &CurrentSourceCleanupError{cause: errors.Join(cause, err), stream: stream}
		}
		return nil, cause
	}
	constructed, constructedSkins, err := stream.constructRecords(header)
	if err != nil {
		return fail(err)
	}

	walk, err := walkNIFRecordsSource(data, header, stream)
	if err != nil {
		return fail(err)
	}
	if assets != nil && assets.extendedNAP != nil {
		if err = stream.extendAlphaTargets(path, walk.Records, assets.extendedNAP); err != nil {
			return fail(err)
		}
		if err = stream.extendTextureTargets(path, walk.Records, assets.extendedNAP); err != nil {
			return fail(err)
		}
	}
	geometry, err := geometryFromWalk(data, header, walk, true)
	if err != nil {
		return fail(err)
	}
	whole, err := geometry.prepareRig(data)
	if err != nil {
		return fail(err)
	}
	whole.sourcePath = path
	whole.billboards = billboards
	if resolve != nil {
		factory, err = resolve(CurrentSourceView{
			stream: stream, rig: whole,
			Path: path, Data: whole.sourceData,
			Header: whole.geometry.Header, Walk: &whole.geometry.Walk,
		})
		if err != nil {
			return fail(err)
		}
	}
	tree := p.NewCurrentTree(clock)
	if assets != nil {
		tree.graphicsRandom = assets.graphicsRandom
		tree.pathBankProcess = assets.pathBankProcess
	}
	origin, err := tree.importRigSkins(whole, factory, constructed, constructedSkins, caller, stream)
	pendingRootNil := origin != nil && caller == CurrentSourceCallerFirstNode &&
		origin.root == -1 && errors.Is(err, ErrCurrentSourceRootNil)
	if err != nil && !pendingRootNil {
		return fail(err)
	}
	if err := stream.cleanup(); err != nil {

		return nil, &CurrentSourceCleanupError{cause: err, stream: stream, unpublished: origin}
	}
	if onStreamReturn != nil {
		if err := onStreamReturn(); err != nil {
			return nil, &CurrentSourceCleanupError{cause: err, stream: stream, unpublished: origin}
		}
	}
	if pendingRootNil {

		return fail(err)
	}
	if err := stream.retainSourceLocal(origin); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: stream, unpublished: origin}
	}
	if beforeSourceOutput != nil {
		if err := beforeSourceOutput(origin); err != nil {

			return nil, &CurrentSourceCleanupError{cause: err, stream: stream, unpublished: origin}
		}
	}
	if err := stream.retainSourceOutput(origin); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: stream, unpublished: origin}
	}
	if err := stream.cleanupSourceRoots(); err != nil {
		return nil, &CurrentSourceCleanupError{cause: err, stream: stream, unpublished: origin}
	}
	return origin, nil
}

func (s *CurrentTree) EffectIdentity(object int) (EffectIdentity, error) {
	if s == nil || !s.valid(object) {
		return EffectIdentity{}, errors.New("invalid CURRENT effect identity target")
	}
	id := s.nodes[object].effectIdentity
	if id.issuer == nil || id.index < 2 {
		return EffectIdentity{}, unsupportedCurrent("CURRENT AV %d has no qualified DynamicEffect construction", object)
	}
	return id, nil
}

func (i *CurrentImport) EffectIdentityForRecord(record int) (EffectIdentity, error) {
	if i == nil || i.tree == nil {
		return EffectIdentity{}, errors.New("invalid CURRENT effect import")
	}
	object, err := i.RecordObject(record)
	if err != nil {
		return EffectIdentity{}, err
	}
	return i.tree.EffectIdentity(object)
}

func (i *CurrentImport) EffectObjects() []int {
	if i == nil || i.tree == nil {
		return nil
	}
	var objects []int
	for _, object := range i.occurrences {
		if !i.tree.valid(object) {
			continue
		}
		node := i.tree.nodes[object]
		if node.record != nil && !node.replaced {
			if _, effect := dynamicEffectKind(node.record.Type); effect {
				objects = append(objects, object)
			}
		}
	}
	return objects
}

func (s *CurrentTree) EffectKind(object int) (DynamicEffectKind, error) {
	if s == nil || !s.valid(object) || s.nodes[object].record == nil || s.nodes[object].replaced {
		return "", errors.New("invalid CURRENT dynamic effect target")
	}
	if kind, effect := dynamicEffectKind(s.nodes[object].record.Type); effect {
		return kind, nil
	}
	return "", errors.New("CURRENT object is not a dynamic effect")
}

func (s *CurrentTree) EffectExclusions(object int) ([]int, error) {
	if _, err := s.EffectIdentity(object); err != nil {
		return nil, err
	}
	return slices.Clone(s.nodes[object].effectExclusions), nil
}

func (i *CurrentImport) linkEffectExclusions() error {
	return i.linkEffectExclusionsObjects(i.occurrences)
}

func (i *CurrentImport) linkEffectExclusionsObjects(objects []int) error {
	for _, object := range objects {
		node := i.tree.nodes[object]
		if node.effectIdentity.issuer == nil {
			continue
		}
		for _, ref := range node.record.References {
			if ref.Value < 0 || !strings.HasPrefix(ref.Role, "affected-node[") {
				continue
			}

			if len(i.records[int(ref.Value)]) == 0 {
				continue
			}
			target, err := i.RecordObject(int(ref.Value))
			if err != nil {
				return fmt.Errorf("CURRENT effect exclusion: %w", err)
			}
			node.effectExclusions = append(node.effectExclusions, target)
		}
	}
	return nil
}

func (n *plotCurrentAV) dynamicLight() bool {
	return !n.replaced && n.record != nil && n.record.Light != nil
}

func (s *CurrentTree) NewDynamicEffect(issuer *EffectIssuer, kind DynamicEffectKind, name string) (int, error) {
	if s == nil || s.observation || issuer == nil || s.effects != nil && s.effects != issuer {
		return -1, errors.New("generated DynamicEffect has a foreign or absent process owner")
	}
	if kind != DynamicAmbientLight && kind != DynamicDirectionalLight && kind != DynamicTextureEffect {
		return -1, unsupportedCurrent("generated %s constructor state is unqualified", kind)
	}
	node, err := issuer.constructAV(kind)
	if err != nil {
		return -1, err
	}

	one := NIFVec3{X: 1, Y: 1, Z: 1}
	local := rawPlotTransform(node.local)
	record := NIFRecordRange{Type: string(kind), Name: name, Local: &local, Flags: 0x10}
	node.record = &record
	node.nameOwner = currentNameOwner{manager: issuer.currentNames()}
	if err := node.replacePhysicalName(currentNameLiteral(name, name != "")); err != nil {
		return -1, err
	}
	record = *node.record
	if kind == DynamicTextureEffect {
		value := node.texture.sourceValue(node.effectEnabled)
		record.Environment = &value
		record.References = []NIFRawReference{{Role: "texture", Value: -1}}
	} else {
		record.Light = &NIFLight{Enabled: true, Dimmer: 1, Ambient: one, Diffuse: one, Specular: one}
	}
	geometry := &Geometry{Walk: NIFRecordWalk{Records: []NIFRecordRange{record}, Roots: []NIFRawReference{{Value: 0}}}}
	rig, err := geometry.prepareRig(nil)
	if err != nil {
		return -1, err
	}
	imported, err := s.importRig(rig, nil, map[int]*plotCurrentAV{0: node}, CurrentSourceCallerDefault)
	if err != nil {
		return -1, err
	}
	s.effects = issuer
	return imported.root, nil
}

func (p *EffectIssuer) LoadSourceForCaller(rig *Rig, clock *InlineTimeCache, factory CurrentRuntimeFactory, caller CurrentSourceCaller) (*CurrentImport, error) {
	if rig == nil {
		return nil, errors.New("SOURCE construction requires a source rig")
	}
	return p.loadSourceBytes(rig.sourceData, rig.sourcePath, rig.billboards, clock, factory, caller)
}

func (p *EffectIssuer) LoadSourceBytesForCaller(data []byte, path string, clock *InlineTimeCache, factory CurrentRuntimeFactory, caller CurrentSourceCaller) (*CurrentImport, error) {
	return p.loadSourceBytes(data, path, false, clock, factory, caller)
}
