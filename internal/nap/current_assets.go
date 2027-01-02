// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"reflect"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/graphicscrt"
)

type CurrentAsset struct {
	missing     *fs.PathError
	plotLayouts plotRecordCache
	cacheCell   *currentAssetsCacheCell
	Origin      *CurrentImport
	Reference   AssetRef
	Path        string
	runtime     CurrentAssetRuntime
	root        *CurrentAVSlot
}

type CurrentAssets struct {
	cachedAVCount, cachedKFCount                  uint32
	pathBankProcess                               CurrentPathBankProcess
	graphicsRandom                                *graphicscrt.Stream
	catalog                                       *assets.Catalog
	issuer                                        *EffectIssuer
	clock                                         *InlineTimeCache
	cached                                        map[string]*CurrentAsset
	cachedKF                                      map[string]*CurrentKFSource
	cachedKFM                                     map[string]*CurrentKFMSource
	resourceLog                                   func(CurrentResourceFailure) error
	kfmCacheHits, kfmSourceLoads, kfmLoadFailures uint32
	kfSourceLoads, kfNativeClones, kfLoadFailures uint32
	avMemoryCopies                                uint32
	kfMemoryCopies                                uint32
	geometry                                      GeometryResidencyBackend
	shaderFactory                                 *currentShaderFactory
	runtimeResolver                               CurrentAssetRuntimeResolver
	sourcePalette                                 *currentSourceTexturePalette
	retainedSourceTextures                        []*CurrentSourceTextureSlot
	refused                                       map[string]*refusedModel
	refusedReport                                 func(string, error)
	packedTextureReport                           func(model, leaf, matched string)
	ddsCapsRepair                                 func(DDSHeaderIssue)
	extendedNAP                                   func(string)
}

func (a *CurrentAssets) SetExtendedNAP(report func(string)) {
	a.extendedNAP = report
}

func (a *CurrentAssets) SetGeometryBackend(backend GeometryResidencyBackend) {
	a.geometry = backend
}

func NewCurrentAssets(catalog *assets.Catalog, issuer *EffectIssuer, clock *InlineTimeCache) (*CurrentAssets, error) {
	return NewCurrentAssetsWithRuntimeResolver(catalog, issuer, clock, nil)
}

func NewCurrentAssetsWithRuntimeResolver(catalog *assets.Catalog, issuer *EffectIssuer, clock *InlineTimeCache, resolve CurrentAssetRuntimeResolver) (*CurrentAssets, error) {
	if catalog == nil || issuer == nil || clock == nil {
		return nil, errors.New("CURRENT asset owner requires catalog, process issuer and clock")
	}
	if issuer.sourceInitializationIssue != nil {
		return nil, issuer.sourceInitializationIssue
	}
	a := &CurrentAssets{catalog: catalog, issuer: issuer, clock: clock, cached: make(map[string]*CurrentAsset), runtimeResolver: resolve}
	palette, err := newCurrentSourceTexturePalette(issuer, false)
	if err != nil {
		return a, err
	}
	palette.game = true
	if err := setCurrentSourceTexturePalette(&a.sourcePalette, palette); err != nil {
		return a, err
	}

	if err := issuer.installSourceTexturePalette(palette); err != nil {
		return a, err
	}
	return a, nil
}

func NewCurrentAssetsWithGraphicsRuntime(catalog *assets.Catalog, issuer *EffectIssuer, clock *InlineTimeCache, resolve CurrentAssetRuntimeResolver, random *graphicscrt.Stream) (*CurrentAssets, error) {
	if random == nil {
		return nil, errors.New("CURRENT graphics runtime requires its borrowed random stream")
	}
	owner, err := NewCurrentAssetsWithRuntimeResolver(catalog, issuer, clock, resolve)
	if err != nil {
		return nil, err
	}
	owner.graphicsRandom = random
	return owner, nil
}

func NewCurrentAssetsWithPathBankProcess(catalog *assets.Catalog, issuer *EffectIssuer, clock *InlineTimeCache, resolve CurrentAssetRuntimeResolver, random *graphicscrt.Stream, process CurrentPathBankProcess) (*CurrentAssets, error) {
	identity := reflect.ValueOf(process)
	if !identity.IsValid() || identity.Kind() != reflect.Pointer || identity.IsNil() {
		return nil, errors.New("CURRENT Path banking requires a stable borrowed process pointer")
	}
	owner, err := NewCurrentAssetsWithGraphicsRuntime(catalog, issuer, clock, resolve, random)
	if err != nil {
		return nil, err
	}
	owner.pathBankProcess = process
	return owner, nil
}

type missingModelFile struct {
	cause      error
	effectPath string
}

func (e *missingModelFile) Error() string { return e.cause.Error() }
func (e *missingModelFile) Unwrap() error { return e.cause }

func CurrentModelFileMissing(err error) bool {
	_, ok := err.(*missingModelFile)
	return ok
}

func CurrentEffectFileMissing(err error, path string) bool {
	miss, ok := err.(*missingModelFile)
	return ok && path != "" && miss.effectPath == path
}

func (a *CurrentAssets) Acquire(file string, flags uint32) (result *CurrentAsset, err error) {
	return a.acquireModel(file, flags, nil, ordinaryModel)
}

func (a *CurrentAssets) AcquireEffect(file string, flags uint32) (*CurrentAsset, error) {
	return a.acquireModel(file, flags, nil, effectModel)
}

func (a *CurrentAssets) AcquirePlayerModel(file string, flags uint32, observer CurrentAssetAcquireObserver) (*CurrentAsset, error) {
	return a.acquireObserved(file, flags, observer, playerModel)
}

func (a *CurrentAssets) AcquireUnitModel(file string, flags uint32, observer CurrentAssetAcquireObserver) (*CurrentAsset, error) {
	return a.acquireObserved(file, flags, observer, unitModel)
}

type modelUse uint8

const (
	ordinaryModel modelUse = iota
	effectModel
	playerModel
	unitModel
)

func (use modelUse) playerMaps() bool { return use == playerModel || use == unitModel }

func (a *CurrentAssets) acquireModelOnce(file string, flags uint32, observed *currentAssetAcquireTrace, use modelUse, attempt *modelAttempt) (result *CurrentAsset, err error) {
	effect := use == effectModel && flags == 0x24
	requested := file
	if a == nil || a.catalog == nil || a.issuer == nil || a.clock == nil {
		return nil, errors.New("uninitialized CURRENT asset owner")
	}
	if file == "" {
		return nil, errors.New("empty CURRENT asset path")
	}
	switch flags {
	case 2, 4, 8, 0x22, 0x24, 0x28, 0x42, 0x44, 0x62, 0x64, 0x68, 0xa4, 0xe4:
	default:
		return nil, unsupportedCurrent("CURRENT asset %s requires loader flags %#x", file, flags)
	}
	request := &currentAssetNameRequest{owner: currentNameOwner{manager: a.issuer.currentNames()}, phase: "acquire asset name"}

	defer func() {
		if err != nil && !request.owner.released {
			err = retainCurrentAssetNameRequest(err, request)
		}
	}()
	if err = request.owner.manager.load(&request.owner, currentNameLiteral(file, true)); err != nil {
		return nil, err
	}
	file, _, err = request.owner.value()
	if err != nil {
		return nil, err
	}
	attempt.file, attempt.request = file, request
	canMarkMissing := use.playerMaps() && flags&0x80 == 0 && a.refusedReport != nil
	refused := a.refused[file]
	if refused != nil && flags&0x80 != 0 {
		if err := request.owner.release(); err != nil {
			return nil, err
		}
		return nil, &missingModelFile{cause: refused}
	}
	request.phase = "initialize local asset handle"

	local := new(CurrentAVSlot)
	var lower, cacheArgument, cacheValue, cacheEntry, output *CurrentAVSlot
	var memory *currentAVMemoryRoundtrip
	cachePublished, pendingClear := false, false
	var refusedPrepareRoot CurrentAVReference
	var refusedPrepareSource *CurrentAsset
	clear := func(slot *CurrentAVSlot) error {
		if err := slot.Clear(); err != nil {
			pendingClear = true
			return err
		}
		return nil
	}
	defer func() {
		if err == nil {
			return
		}
		if memory != nil && !memory.callerComplete {
			err = &CurrentAVMemoryAcquisitionError{cause: err, frame: memory}
			return
		}
		unpublishedCache := cacheEntry
		if cachePublished {
			unpublishedCache = nil
		}
		started := observed.beginCleanup(err, pendingClear, cachePublished)
		err = abandonCurrentAssetSlots(err, pendingClear, output, unpublishedCache, cacheValue, cacheArgument, lower, local)
		observed.end("cleanup", started, err)
		if _, pending := err.(*CurrentAssetCleanupError); !pending && result == nil && output == nil && !pendingClear && local.Borrow().IsNull() && !refusedPrepareRoot.IsNull() {
			err = a.certifyDetachedClonePreparation(err, file, flags, refusedPrepareRoot, refusedPrepareSource)
		}
	}()
	lookupStarted := observed.begin("cache_lookup")
	source, hit := a.cached[file]
	if hit && source != nil && source.missing != nil && !canMarkMissing {
		if err := request.owner.release(); err != nil {
			return nil, err
		}
		miss := &missingModelFile{cause: source.missing}
		if effect {
			miss.effectPath = requested
		}
		return nil, miss
	}
	if effect && hit && source != nil && source.Origin != nil {
		if playback := source.Origin.controls; playback != nil && len(playback.morphs) != 0 {
			source, hit = nil, false
		}
	}
	if observed != nil {
		observed.value.CacheKnown, observed.value.CacheHit = true, hit
	}
	observed.end("cache_lookup", lookupStarted, nil)
	copyReached := hit
	if hit {
		if source == nil || source.root == nil || source.root.Borrow().IsNull() {
			return nil, unsupportedCurrent("CURRENT cache entry %s has no physical payload owner", file)
		}
		if state := source.root.node.effectLifetime; state != nil && state.terminal {
			return nil, unsupportedCurrent("CURRENT cache entry %s is pending terminal release", file)
		}
		if observed != nil {
			observed.value.ReferenceKnown, observed.value.Reference = true, source.Reference
		}

		if err := local.Set(source.root.Borrow()); err != nil {
			return nil, err
		}
		attempt.opened = source.missing == nil
	} else {

		loadFlags := flags
		if flags&6 != 0 && flags&0x28 != 0 {
			loadFlags |= 0x10
		}
		if observed != nil {
			observed.value.LoadFlagsKnown, observed.value.LoadFlags = true, loadFlags
		}

		fileStream, err := newCurrentSourceStreamOwner(a.issuer)
		holdFilePrefix := func(cause error) error {
			if fileStream == nil {
				return cause
			}
			return &CurrentSourceCleanupError{cause: cause, stream: fileStream}
		}
		if err != nil {
			return nil, holdFilePrefix(err)
		}
		fileStream.modelUse = use

		previousFile, err := a.issuer.replaceSourceFileReference(file)
		if err != nil {
			return nil, holdFilePrefix(err)
		}
		restoreSourceFileReference := func() error {
			_, err := a.issuer.replaceSourceFileReference(previousFile)
			if err == nil {
				attempt.restore = nil
			}
			return err
		}
		attempt.restore = restoreSourceFileReference

		if err := fileStream.setFilename(file); err != nil {
			return nil, holdFilePrefix(err)
		}
		openStarted := observed.begin("open")
		reader, opened, matched, err := a.openModelFile(fileStream.filename)
		if matched != "" {
			if err = fileStream.setFilename(matched); err == nil {
				_, err = a.issuer.replaceSourceFileReference(matched)
			}
			if err != nil {
				err = errors.Join(err, reader.Close())
			}
		}
		var missing *fs.PathError
		if miss, ok := err.(*fs.PathError); ok && miss.Op == "source-file" && miss.Err == fs.ErrNotExist && canMarkMissing {
			missing = miss
			a.refusedReport(file, miss)
			marker := missingModelData()
			opened = assets.Source{Layer: "Generated", Path: file, Size: int64(len(marker))}
			reader, err = io.NopCloser(bytes.NewReader(marker)), nil
		}
		if observed != nil && err == nil {
			observed.value.ReferenceKnown = true
			observed.value.Reference = AssetRef{Source: opened}
		}
		observed.end("open", openStarted, err)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, holdFilePrefix(err)
			}

			if suffix := restoreSourceFileReference(); suffix != nil {
				return nil, holdFilePrefix(errors.Join(err, suffix))
			}
			if suffix := fileStream.cleanup(); suffix != nil {
				return nil, holdFilePrefix(errors.Join(err, suffix))
			}
			if suffix := fileStream.cleanupSourceRoots(); suffix != nil {
				return nil, holdFilePrefix(errors.Join(err, suffix))
			}
			request.phase = "release missing asset request"
			if flags&0x80 != 0 {
				request.phase = "release asset request on early exit"
			}
			if suffix := request.owner.release(); suffix != nil {
				return nil, errors.Join(err, suffix)
			}
			if miss, ok := err.(*fs.PathError); ok && miss.Op == "source-file" && miss.Err == fs.ErrNotExist {
				completed := &missingModelFile{cause: miss}
				if effect {
					completed.effectPath = requested
				}
				return nil, completed
			}
			return nil, err
		}
		attempt.opened = missing == nil
		readStarted := observed.begin("read_close_length_hash")
		data, ref, err := sourceBytesFromReader(reader, opened)
		if observed != nil && err == nil {
			observed.value.ReferenceKnown, observed.value.Reference = true, ref
		}
		observed.end("read_close_length_hash", readStarted, err)
		if refused != nil {
			data, err = emptyModelData(), nil
		}
		if err != nil {
			return nil, holdFilePrefix(err)
		}
		if effect {
			controller, e := unsupportedCloneController(data)
			if e != nil {
				return nil, holdFilePrefix(e)
			}
			if controller == "NiGeomMorpherController" {

				flags, loadFlags = 4, 4
			}
		}
		var runtime CurrentAssetRuntime
		var resolve CurrentSourceRuntimeResolver
		if a.runtimeResolver != nil {
			resolve = func(view CurrentSourceView) (CurrentRuntimeFactory, error) {
				selected, err := a.runtimeResolver(view, ref)
				if err != nil {
					return nil, err
				}
				runtime, err = checkedCurrentAssetRuntime(selected)
				return runtime.Source, err
			}
		}

		beforeSourceOutput := func(origin *CurrentImport) error {
			if err := runtime.bind(origin); err != nil {
				return fmt.Errorf("bind CURRENT SOURCE runtime %s: %w", file, err)
			}
			source = &CurrentAsset{Origin: origin, Reference: ref, Path: file, runtime: runtime, missing: missing}

			if err := origin.Tree().SetName(origin.Root(), file); err != nil {
				return err
			}
			if loadFlags&0x10 == 0 {
				started := observed.begin("source_prepare")
				err := origin.Prepare()
				observed.end("source_prepare", started, err)
				if err != nil {
					return fmt.Errorf("prepare CURRENT SOURCE %s: %w", file, err)
				}
			}
			if loadFlags&0x40 != 0 {
				if a.geometry == nil {
					return unsupportedCurrent("CURRENT asset %s requires cold renderer residency", file)
				}
				started := observed.begin("source_residency")
				err := origin.ResideGeometry(a.geometry)
				observed.end("source_residency", started, err)
				if err != nil {
					return fmt.Errorf("reside CURRENT SOURCE %s: %w", file, err)
				}
			}
			started := observed.begin("source_manager")
			err := origin.prepareAssetManager()
			observed.end("source_manager", started, err)
			if err != nil {
				return fmt.Errorf("prepare CURRENT source manager %s: %w", file, err)
			}
			return nil
		}

		sourceStarted := observed.begin("source")
		origin, err := a.issuer.loadSourceBytesResolvedStream(data, file, false, a.clock, nil, resolve, a, fileStream, CurrentSourceCallerFirstNode, beforeSourceOutput, restoreSourceFileReference)
		observed.end("source", sourceStarted, err)
		if err != nil {
			return nil, fmt.Errorf("load CURRENT SOURCE %s: %w", file, err)
		}
		lower = origin.sourceRoot
		if lower == nil || lower.Borrow().IsNull() {
			return nil, unsupportedCurrent("CURRENT SOURCE %s returned no physical root owner", file)
		}

		if err := local.Set(lower.Borrow()); err != nil {
			return nil, err
		}
		if err := clear(lower); err != nil {
			return nil, err
		}
		origin.sourceRoot = nil
		if flags&0x28 != 0 {

			cacheArgument, cacheValue, cacheEntry = new(CurrentAVSlot), new(CurrentAVSlot), new(CurrentAVSlot)
			if err := cacheArgument.Set(local.Borrow()); err != nil {
				return nil, err
			}
			if err := cacheValue.Set(cacheArgument.Borrow()); err != nil {
				return nil, err
			}
			if err := cacheEntry.Set(cacheValue.Borrow()); err != nil {
				return nil, err
			}
			if err := clear(cacheValue); err != nil {
				return nil, err
			}
			source.root = cacheEntry
			source.cacheCell = a.publishAVCacheCell(file, cacheEntry)
			a.cached[file] = source
			cachePublished = true
			if observed != nil {
				observed.value.CachePublished = true
			}
			if err := clear(cacheArgument); err != nil {
				return nil, err
			}
			copyReached = true
		}
	}
	selected, selectedRuntime, selectedReference := source.Origin, source.runtime, source.Reference
	copied := copyReached && flags&2 != 0
	cloned := copyReached && !copied && flags&4 != 0
	if copied {
		memory = &currentAVMemoryRoundtrip{key: file, callerLocal: local}
		started := observed.begin("memory_roundtrip")
		err = a.roundtripAVMemory(memory, local.Borrow())
		observed.end("memory_roundtrip", started, err)
		if err != nil {
			return nil, err
		}
		memory.phase = "identify cached NiNode"
		var ref CurrentAVReference
		if n := memory.outerOutput.value.av; n != nil {
			node, castErr := currentSourceNiNode(n.record)
			if castErr != nil {
				return nil, castErr
			}
			if node {
				ref = CurrentAVReference{node: n}
			}
		}
		memory.phase = "retain cached NiNode"
		if err = local.Set(ref); err != nil {
			return nil, err
		}
		selected, selectedRuntime, selectedReference = memory.origin, memory.runtime, memory.reference
		if !ref.IsNull() {
			if selected == nil || selected.tree == nil || !selected.tree.valid(selected.root) || selected.tree.nodes[selected.root] != ref.node {
				return nil, errors.New("memory AV return lost its actual import namespace")
			}
			if err = selectedRuntime.bind(selected); err != nil {
				return nil, err
			}
		}
		if flags&0x10 == 0 {
			memory.phase = "prepare cached NiNode"
			if ref.IsNull() {
				return nil, unsupportedCurrent("memory AV returned NULL before Prepare")
			}
			started := observed.begin("memory_prepare")
			err = selected.Prepare()
			observed.end("memory_prepare", started, err)
			if err != nil {
				return nil, err
			}
		}
		a.avMemoryCopies++
		memory.phase = "copy cached node name"
		name, present, nameErr := local.Borrow().PhysicalName()
		if nameErr != nil {
			return nil, nameErr
		}
		if !present {
			return nil, unsupportedCurrent("cannot format %%s_copy without a node name")
		}
		if err = selected.Tree().SetName(selected.Root(), name+"_copy"); err != nil {
			return nil, err
		}
		memory.phase = "release cached node on return"
		if err = memory.outerOutput.Clear(); err != nil {
			return nil, err
		}
		memory.callerComplete = true
	} else if cloned {
		cloneStarted := observed.begin("native_clone")
		clone, err := source.Origin.NativeClone(-1, a.clock, source.runtime.NativeClone)
		observed.end("native_clone", cloneStarted, err)
		if err != nil {
			return nil, fmt.Errorf("native clone CURRENT asset %s: %w", file, err)
		}
		ref, err := clone.RootReference()
		if err != nil {
			return nil, err
		}

		if err := local.Set(ref); err != nil {
			return nil, err
		}
		if err := source.runtime.bind(clone); err != nil {
			return nil, fmt.Errorf("bind CURRENT clone runtime %s: %w", file, err)
		}
		if flags&0x10 == 0 {
			started := observed.begin("clone_prepare")
			err := clone.Prepare()
			observed.end("clone_prepare", started, err)
			if err != nil {
				refusedPrepareRoot, refusedPrepareSource = ref, source
				return nil, fmt.Errorf("prepare CURRENT clone %s: %w", file, err)
			}
		}
		name, _, nameErr := local.Borrow().PhysicalName()
		if nameErr != nil {
			return nil, nameErr
		}
		if err := clone.Tree().SetName(clone.Root(), name+"_clone"); err != nil {
			return nil, err
		}
		selected = clone
	}
	request.phase = "release asset request"
	if err = request.owner.release(); err != nil {
		return nil, err
	}
	outputStarted := observed.begin("output")
	output = new(CurrentAVSlot)
	if err := output.Set(local.Borrow()); err != nil {
		observed.end("output", outputStarted, err)
		return nil, err
	}
	if err := clear(local); err != nil {
		observed.end("output", outputStarted, err)
		return nil, err
	}
	result = &CurrentAsset{Origin: selected, Reference: selectedReference, Path: file, runtime: selectedRuntime, root: output}
	if copied || cloned || !copyReached {

		selected.sourceRoot = output
	}
	observed.end("output", outputStarted, nil)
	return result, nil
}
