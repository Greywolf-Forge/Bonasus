// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
)

type CurrentWorld func(occurrence int) (lsystem.DefinitionTransform, error)

type CurrentRuntime interface {
	SampleOwner(int, float32, *InlineTimeCache) error
	SampleNode(int, PoseNode, float32, *InlineTimeCache) (PoseNode, error)

	UpdateWorld(int, lsystem.DefinitionTransform, lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error)
	AdvanceSystem(int, float32, *InlineTimeCache) error
	LocalBound(int) (NIFBoundingSphere, error)
}

type CurrentUpdate struct {
	Time                     float32
	VisitHidden, Controllers bool
	legacyMeshActive         map[*plotCurrentAV]bool
}

type CurrentTree struct {
	observation     bool
	pathBankProcess CurrentPathBankProcess
	graphicsRandom  *graphicscrt.Stream

	rigidDrawScratch      *CurrentShaderDrawScratch
	plotCloneRequest      *plotCurrentCloneRequest
	plotCloneReceipt      *plotCurrentCloneReceipt
	plotExecution         *currentPlotExecutionState
	cloneLineageSink      func(*currentCloneLineage)
	ordinaryCull          *currentCullState
	drawPublication       *currentDrawPublication
	cullPublication       *currentCullMarker
	cullPublicationSelf   *CurrentTree
	shadowMaterialPending *currentUnitShadowMaterial
	root                  int
	owner                 lsystem.DefinitionTransform
	ownerSet              bool
	nodes                 []*plotCurrentAV
	imports               []*CurrentImport
	clock                 *InlineTimeCache
	attachments           []CurrentAttachment
	actors                []*CurrentActor
	effects               *EffectIssuer
	sunBank               *CurrentLightCapture
	sunNodes              int
	skins                 map[*CurrentSkinInstance]*currentSkinState
	shaders               map[*CurrentGeometryShader]*currentShaderState
}

type CurrentImport struct {
	identity            CurrentImportIdentity
	extensionReport     func(string)
	effectNameIssues    map[effectTargetIssue]bool
	effectSockets       map[int]bool
	zeroScaleBillboards map[uint32]bool
	physicalSource      bool
	sourceRoot          *CurrentAVSlot
	sourceTextures      map[int]*currentSourceTexture
	tree                *CurrentTree
	rig                 *Rig
	root                int
	occurrences         []int
	records             map[int][]int
	runtime             CurrentRuntime
	actor               *CurrentActor
	managed             *currentControllerBank
	controls            *InlinePlayback
	controllerIssues    map[int32]error
	lightValues         map[int32]*CurrentLightState
	lightControls       map[int32]*currentLightController
	skinRecords         map[int]*CurrentSkinInstance
	unitAlphas          map[int32]*NIFAlphaPropertyRaw
	unitRasters         map[int32]*NIFPropertyRaw
	normalTableVisitor  CurrentNormalTableVisitor
	refusedControllers  []int32
}

func (i *CurrentImport) Root() int               { return i.root }
func (i *CurrentImport) Runtime() CurrentRuntime { return i.runtime }
func (i *CurrentImport) Tree() *CurrentTree      { return i.tree }
func (i *CurrentImport) Rig() *Rig               { return i.rig }
func (i *CurrentImport) World(occurrence int) (lsystem.DefinitionTransform, error) {
	if occurrence < 0 || occurrence >= len(i.occurrences) {
		return lsystem.DefinitionTransform{}, fmt.Errorf("CURRENT occurrence %d outside import", occurrence)
	}
	return i.tree.World(i.occurrences[occurrence])
}
func (i *CurrentImport) Object(occurrence int) (int, error) {
	if occurrence < 0 || occurrence >= len(i.occurrences) {
		return -1, fmt.Errorf("CURRENT occurrence %d outside import", occurrence)
	}
	return i.occurrences[occurrence], nil
}
func (i *CurrentImport) RecordObject(record int) (int, error) {
	found := i.records[record]
	if len(found) != 1 {
		return -1, fmt.Errorf("CURRENT source record %d has %d AV occurrences", record, len(found))
	}
	return found[0], nil
}

func NewCurrentTree(clock *InlineTimeCache) *CurrentTree {
	return &CurrentTree{root: -1, owner: plotIdentity(), clock: clock}
}
func (s *CurrentTree) Root() int { return s.root }

func PrepareCurrentRig(data []byte, h NIFContainerHeader, walk NIFRecordWalk) (*Rig, error) {
	geometry, err := geometryFromWalk(data, h, walk, false)
	if err != nil {
		return nil, err
	}
	return geometry.prepareRig(data)
}

func (s *CurrentTree) NewNode(name string) int {
	return s.NewNodeWithCapacity(name, 0)
}

func (s *CurrentTree) NewNodeWithCapacity(name string, capacity uint16) int {
	return s.newNodeWithCapacity(name, capacity, false)
}

func (s *CurrentTree) newNodeWithCapacity(name string, capacity uint16, billboard bool) int {
	if s == nil || s.observation {
		panic("CURRENT node construction requires a live namespace")
	}
	id := len(s.nodes)
	node := newCurrentAV(s.constructionProfile())
	node.record = &NIFRecordRange{Type: "NiNode"}
	if err := initializeCurrentNodeConstructor(node, s.effects, capacity); err != nil {
		panic("invalid fresh NiNode constructor: " + err.Error())
	}
	node.unitProperties.linked = true
	node.effectLifetime.namespace = s
	node.namePresent, node.record.Name = name != "", name
	if s.effects != nil {
		node.namePresent = false
		node.nameOwner = currentNameOwner{manager: s.effects.currentNames()}
		if err := node.replacePhysicalName(currentNameLiteral(name, name != "")); err != nil {
			panic("invalid fresh NiNode name: " + err.Error())
		}
	}
	if billboard {
		node.record.Type = "NiBillboardNode"
		node.initCurrentBillboard()
	}
	node.effectLinksObserved = true
	s.nodes = append(s.nodes, node)
	if s.root < 0 {
		s.root = id
	}
	return id
}

func (s *CurrentTree) Import(rig *Rig, factory func(CurrentWorld) (CurrentRuntime, error)) (*CurrentImport, error) {
	return s.importRig(rig, factory, nil, CurrentSourceCallerDefault)
}

func (s *CurrentTree) ImportForCaller(rig *Rig, factory func(CurrentWorld) (CurrentRuntime, error), caller CurrentSourceCaller) (*CurrentImport, error) {
	return s.importRig(rig, factory, nil, caller)
}

func (s *CurrentTree) importRig(rig *Rig, factory CurrentRuntimeFactory, constructed map[int]*plotCurrentAV, caller CurrentSourceCaller) (*CurrentImport, error) {
	return s.importRigSkins(rig, factory, constructed, nil, caller)
}

func (s *CurrentTree) importRigSkins(rig *Rig, factory CurrentRuntimeFactory, constructed map[int]*plotCurrentAV, constructedSkins map[int]*currentSkinState, caller CurrentSourceCaller, streams ...*currentSourceStream) (*CurrentImport, error) {
	physicalSource := len(streams) != 0 && streams[0] != nil
	linkOnly := physicalSource && streams[0].kfSource
	rootRecord := -1
	var selectionErr error
	if !linkOnly {
		rootRecord, selectionErr = caller.selectRootRecord(rig)
	}

	pendingRootNil := physicalSource && caller == CurrentSourceCallerFirstNode &&
		errors.Is(selectionErr, ErrCurrentSourceRootNil)
	if selectionErr != nil && !pendingRootNil {
		return nil, selectionErr
	}
	begin := len(s.nodes)
	source := &CurrentImport{identity: newCurrentImportIdentity(), physicalSource: physicalSource, tree: s, rig: rig, root: -1, records: make(map[int][]int)}
	if physicalSource && streams[0].assets != nil {
		source.extensionReport = streams[0].assets.extendedNAP
	}
	shapes := make(map[int]*RestShape, len(rig.shapes))
	for i := range rig.shapes {
		shapes[int(rig.shapes[i].Object)] = &rig.shapes[i]
	}
	skins, err := source.loadCurrentSkins(constructedSkins, physicalSource)
	if err != nil {
		return nil, err
	}
	skinSlots := make(map[int]*currentGeometrySkinSlot)
	shaderObjects := make(map[int]*CurrentGeometryShader)
	records := rig.geometry.Walk.Records
	geometryData := make(map[int32]*CurrentGeometryData)
	extraObjects := make(map[int]*CurrentExtraData)
	visiting := make(map[int]bool)
	var visit func(int, int) (int, error)
	visit = func(record, parent int) (int, error) {
		if record < 0 || record >= len(records) || records[record].Local == nil || visiting[record] {
			return -1, errors.New("invalid CURRENT source hierarchy")
		}
		if constructed != nil && len(source.records[record]) != 0 {
			if !physicalSource {
				return -1, unsupportedCurrent("SOURCE repeated AV #%d requires its duplicate-child Link contract", record)
			}

			ids := source.records[record]
			n := constructed[record]
			if len(ids) != 1 || n == nil || ids[0] < 0 || ids[0] >= len(s.nodes) ||
				s.nodes[ids[0]] != n || record >= len(streams[0].records) || streams[0].records[record].av != n {
				return -1, errors.New("SOURCE repeated AV lost its unique factory namespace")
			}

			return ids[0], nil
		}
		r := &records[record]
		switch r.Type {
		case "FxWidget", "FxButton", "FxRadioButton":
			if node := constructed[record]; !physicalSource || node == nil || !node.childStorageKnown || r.FxWidget == nil {
				return -1, unsupportedCurrent("CURRENT widget requires a physical factory and Load")
			}
		case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiTriShape", "NiTriStrips":
		case "NiSwitchNode", "NiLODNode":
			node := constructed[record]
			if !physicalSource || node == nil || node.switchState == nil ||
				node.effectSnapshot || node.effectLifetime == nil || !node.childStorageKnown ||
				(r.Type == "NiLODNode" && node.lod == nil) {
				return -1, unsupportedCurrent("CURRENT %s requires its physical SOURCE factory and Load", r.Type)
			}
		case "NiParticles", "NiAutoNormalParticles", "NiRotatingParticles", "NiParticleMeshes":
			if !physicalSource || constructed[record] == nil || constructed[record].geometry == nil {
				return -1, unsupportedCurrent("CURRENT old Particles requires its actual physical SOURCE factory")
			}
		case "NiAmbientLight", "NiDirectionalLight", "NiPointLight", "NiSpotLight":
			if r.Light == nil {
				return -1, errors.New("CURRENT light lacks typed source")
			}
		case "NiCamera":
			if r.Camera == nil {
				return -1, errors.New("CURRENT camera lacks typed source")
			}
		case "NiTextureEffect":
			if err := validateCurrentTextureEffectSource(r, records); err != nil {
				return -1, err
			}
		case "NiParticleSystem", "NiMeshParticleSystem":
			if factory == nil {
				return -1, unsupportedCurrent("CURRENT particle system #%d lacks typed runtime", record)
			}
		default:
			return -1, unsupportedCurrent("CURRENT source #%d %s requires typed runtime", record, r.Type)
		}
		visiting[record] = true
		defer delete(visiting, record)
		id := len(s.nodes)
		n := constructed[record]
		if n == nil {
			n = newCurrentAV(s.constructionProfile())

			if currentPlainNodeBody(r.Type) || r.Type == "NiBillboardNode" {
				n.effectLinks = currentEmptyNodeEffects
			}
			if r.Type == "NiCamera" {
				n.initCurrentCamera()
			}
		}
		n.record, n.origin = r, source
		if physicalSource || n.nameOwner.manager != nil {
			name, present, err := n.nameOwner.physicalValue(n.namePresent)
			if err != nil {
				return -1, err
			}
			metadata := *r
			metadata.Name = name
			n.record, n.namePresent = &metadata, present
		} else {
			n.namePresent = r.Name != ""
		}
		n.occurrence, n.source = len(source.occurrences), record
		if !physicalSource {
			n.parent = parent
		}
		n.local, n.flags = cityTRS(r.Local), r.Flags
		if !physicalSource {
			n.extras = loadCurrentExtras(rig, record, extraObjects)
		}
		if isShaderGeometry(r) && !physicalSource {
			if _, loaded := shaderObjects[record]; !loaded {
				shaderObjects[record] = loadGeometryShader(r)
			}
			n.shader = shaderObjects[record]
		}
		if n.textureEffect() {
			n.effectEnabled = r.Environment.Enabled
			if n.texture == nil {
				n.texture = newCurrentTextureEffect(s.constructionProfile())
			}
			n.texture.loadBinary(r)
			if physicalSource {
				n.texture.sourceTextureObserved = true
			}
		}
		if r.Type == "NiCamera" {
			if n.camera == nil {
				return -1, errors.New("CURRENT Camera lacks its actual constructor payload")
			}
			if !physicalSource {
				n.camera.load(*r.Camera)
			}
		}
		if shape := shapes[record]; shape != nil {
			var v RestShape
			var err error
			if physicalSource {
				v, err = streams[0].geometryShape(rig, r, *shape)
			} else {
				v, err = retainCurrentGeometry(rig, r, *shape, geometryData)
			}
			if err != nil {
				return -1, err
			}
			n.shape = &v
			if n.skinSlot == nil {
				n.skinSlot = skinSlots[record]
				if n.skinSlot == nil {
					n.skinSlot = &currentGeometrySkinSlot{constructed: 1}
				}
			}
			skinSlots[record] = n.skinSlot
			if !physicalSource {
				n.skin, err = source.loadedSkin(r, skins)
				if err != nil {
					return -1, err
				}
			}
		}
		s.nodes = append(s.nodes, n)
		source.occurrences = append(source.occurrences, id)
		source.records[record] = append(source.records[record], id)
		for _, ref := range r.References {
			if !strings.HasPrefix(ref.Role, "child[") {
				continue
			}
			child := -1
			if ref.Value >= 0 {
				var err error
				child, err = visit(int(ref.Value), id)
				if err != nil {
					return -1, err
				}
			}
			if !physicalSource {
				n.children = append(n.children, child)
			}
		}
		return id, nil
	}
	root := -1
	if !pendingRootNil && !linkOnly {
		root, err = visit(rootRecord, -1)
	}
	if err == nil && constructed != nil {

		for record := range rig.detachedAVRoots(rootRecord) {
			if len(source.records[record]) != 0 {
				continue
			}
			if _, err = visit(record, -1); err != nil {
				break
			}
		}
	}
	if err == nil && constructed != nil && !physicalSource {
		err = source.linkEffectExclusions()
	}
	if err == nil && !physicalSource {
		err = source.linkCurrentNodeEffects()
	}
	if err == nil && !physicalSource {
		source.linkCurrentSkins(skins)
	}
	if err == nil {
		source.root = root
		if factory != nil {
			source.runtime, err = factory(source.World)
			if provider, ok := source.runtime.(CurrentControlsProvider); err == nil && ok {
				source.controls = provider.CurrentControls()
			}
			if receiver, ok := source.runtime.(CurrentSourceControlsReceiver); err == nil && ok && source.controls == nil {
				source.controls, source.controllerIssues, err = prepareCurrentInlineVisit(rig, source.visitCurrentInlineOwners, streams...)
				if err == nil {
					err = receiver.BindSourceControls(source.controls)
				}
			}
		} else {
			source.controls, source.controllerIssues, err = prepareCurrentInlineVisit(rig, source.visitCurrentInlineOwners, streams...)
		}
	}
	if err == nil && physicalSource {
		err = streams[0].linkImport(source, skins)
	}
	if err == nil && (pendingRootNil || linkOnly) {

		return source, selectionErr
	}
	if err == nil {
		err = source.prepareCurrentLights()
	}
	if err == nil {
		err = source.bindCurrentLookAts()
	}
	if err == nil {
		err = source.prepareCurrentMorphs()
	}
	if err != nil {

		if !physicalSource {
			s.nodes = s.nodes[:begin]
		}
		return nil, err
	}
	s.imports = append(s.imports, source)
	if len(skins) != 0 {
		if s.skins == nil {
			s.skins = make(map[*CurrentSkinInstance]*currentSkinState)
		}
		for _, state := range skins {
			s.skins[state.identity] = state
		}
	}
	if s.root < 0 {
		s.root = root
	}
	return source, nil
}

func (n *plotCurrentAV) particle() bool {
	return !n.replaced && n.record != nil && (n.record.Type == "NiParticleSystem" || n.record.Type == "NiMeshParticleSystem")
}
func (n *plotCurrentAV) meshParticle() bool {
	return !n.replaced && n.record != nil && n.record.Type == "NiMeshParticleSystem"
}
func (s *CurrentTree) valid(id int) bool {
	if s == nil || id < 0 || id >= len(s.nodes) || s.nodes[id] == nil {
		return false
	}
	life := s.nodes[id].effectLifetime
	return life == nil || !life.retired
}

func (s *CurrentTree) update(id int, full bool) error {
	return s.Update(id, CurrentUpdate{VisitHidden: full, Controllers: true})
}
func (s *CurrentTree) Update(id int, op CurrentUpdate) error {
	return s.updateAV(id, op, true)
}

func (s *CurrentTree) updateAV(id int, op CurrentUpdate, checkHidden bool) error {
	if !s.valid(id) {
		return fmt.Errorf("invalid CURRENT AV %d", id)
	}
	n := s.nodes[id]

	if n.flags&1 != 0 && (checkHidden && !op.VisitHidden || op.VisitHidden && n.record != nil && currentFxWidgetKind(n.record.Type)) {
		return nil
	}
	if n.record != nil && n.record.Type == "NiParticleMeshes" {
		life, err := currentAVLifetimeOf(n)
		if err != nil {
			return err
		}
		if life.terminal || n.replaced || n.geometry == nil {
			return unsupportedCurrent("legacy Mesh Update requires its live derived AV")
		}
		n.legacyMeshTime, n.legacyMeshTimeKnown = math.Float32bits(op.Time), true
		n.legacyMeshC4 = 0
		if op.Controllers {
			n.legacyMeshC4 = 1
		}
		if op.legacyMeshActive == nil {
			op.legacyMeshActive = make(map[*plotCurrentAV]bool)
		}
		if op.legacyMeshActive[n] {
			return unsupportedCurrent("legacy Mesh World reached a recursive physical AV")
		}
		op.legacyMeshActive[n] = true
		defer delete(op.legacyMeshActive, n)
	}
	selectedBillboard := false
	if !n.replaced && n.record != nil && n.record.Type == "NiBillboardNode" {

		metadataOnly := n.origin != nil && !n.origin.physicalSource && n.effectLifetime == nil &&
			!n.childStorageKnown && !n.billboard.modeKnown && !n.billboard.timeKnown
		if !metadataOnly {
			if !op.VisitHidden && n.effectSnapshot {
				return unsupportedCurrent("Billboard +54 requires its live physical receiver")
			}

			if n.effectSnapshot {
				if err := s.requirePlotExecutionUpdateAV(id); err != nil {
					return err
				}
			} else {
				life, err := currentAVLifetimeOf(n)
				if err != nil {
					return err
				}
				if !op.VisitHidden && life.terminal {
					return unsupportedCurrent("Billboard +54 reached a terminal AV prefix")
				}
			}
			if op.VisitHidden {
				if err := n.storeCurrentBillboard50(op.Time, op.Controllers); err != nil {
					return err
				}
			} else {
				if err := n.storeCurrentBillboard54(op.Time, op.Controllers); err != nil {
					return err
				}
				selectedBillboard = true
			}
		}
	}
	if switcher := n.switchState; switcher != nil {
		if err := s.reachedSwitch(id); err != nil {
			return err
		}

		switcher.time = op.Time
		switcher.flags &^= 2
		if op.Controllers {
			switcher.flags |= 2
		}
		if switcher.flags&1 != 0 {
			switcher.generation++
		}
	}
	var runtime CurrentRuntime
	if n.origin != nil && !n.replaced {
		runtime = n.origin.runtime
	}
	world := func() error {
		var parent *lsystem.DefinitionTransform
		if n.parent >= 0 {
			parent = &s.nodes[n.parent].world
		} else if s.ownerSet && id == s.root {
			parent = &s.owner
		}
		previous := n.world
		updateCurrentAVWorld(&n.world, parent, n.local)
		if err := s.updateCurrentAVCollision(id); err != nil {
			return err
		}
		if n.record != nil && n.record.Type == "NiParticleMeshes" {
			return s.updateLegacyParticleMeshWorld(id, op)
		}
		if n.particle() {
			if runtime == nil {
				return errors.New("CURRENT PSys has no data/world owner")
			}
			next, err := runtime.UpdateWorld(n.occurrence, previous, n.world)
			n.world = next
			if err != nil {
				return err
			}
		}
		next := n.world
		if n.texture != nil && !n.replaced {
			n.texture.updateDerived(rawPlotTransform(next))
		}
		if n.camera != nil && !n.replaced {
			n.camera.updateWorld(rawPlotTransform(next))
		}
		if !n.replaced && n.origin != nil {
			n.origin.updateCurrentLightWorld(id)
		}
		return nil
	}

	if n.particle() && !n.meshParticle() {
		if err := world(); err != nil {
			return err
		}
	}
	deferredParticleUpdate := int32(-1)
	if op.Controllers && !n.replaced && n.origin != nil {
		physical, joined := runtime.(CurrentControllerRuntime)
		if runtime != nil && !joined {
			if n.meshParticle() {
				return unsupportedCurrent("MeshSystem requires its physical controller caller")
			}
			if s.clock == nil {
				return errors.New("CURRENT controller update lacks owner clock cache")
			}
			if n.unitProperties != nil {
				if err := s.sampleUnitProperties(n, op.Time); err != nil {
					return err
				}
			} else {
				for i := len(n.record.References) - 1; i >= 0; i-- {
					ref := n.record.References[i]
					if ref.Value >= 0 && strings.HasPrefix(ref.Role, "property[") {
						if err := runtime.SampleOwner(int(ref.Value), op.Time, s.clock); err != nil {
							return err
						}
					}
				}
			}
			value, err := runtime.SampleNode(n.source, PoseNode{Local: rawPlotTransform(n.local), Hidden: n.flags&1 != 0}, op.Time, s.clock)
			if err != nil {
				return err
			}
			n.local = cityTRS(&value.Local)
			n.flags &^= 1
			if value.Hidden {
				n.flags |= 1
			}
			if n.particle() {
				if err := runtime.AdvanceSystem(n.occurrence, op.Time, s.clock); err != nil {
					return err
				}
			}
		} else {
			if n.unitProperties != nil {
				if err := s.sampleUnitProperties(n, op.Time); err != nil {
					return err
				}
			} else {
				for index := len(n.record.References) - 1; index >= 0; index-- {
					ref := n.record.References[index]
					if ref.Value >= 0 && strings.HasPrefix(ref.Role, "property[") {
						if err := n.origin.sampleCurrentOwner(int(ref.Value), -1, op.Time); err != nil {
							return err
						}
						if joined {
							if err := physical.AfterCurrentProperty(int(ref.Value)); err != nil {
								return err
							}
						}
					}
				}
			}
			if n.meshParticle() {
				var err error
				deferredParticleUpdate, err = n.origin.sampleCurrentMeshOwner(n.source, id, op.Time)
				if err != nil {
					return err
				}
			} else if err := n.origin.sampleCurrentOwner(n.source, id, op.Time); err != nil {
				return err
			}
		}
	}
	if op.Controllers && !n.replaced && n.origin == nil && n.drawOrigin != nil {

		if n.controller != nil {
			return unsupportedCurrent("generated contour AV has an unqualified controller head")
		}
		if n.unitProperties != nil {
			if err := s.sampleUnitProperties(n, op.Time); err != nil {
				return err
			}
		}
	}
	if err := world(); err != nil {
		return err
	}

	if n.lod != nil && n.lod.data != nil {
		update := n.lod.data.updateWorld
		if n.lod.data.life.snapshot {
			if err := s.requirePlotExecutionUpdateAV(id); err != nil {
				return err
			}
			update = n.lod.data.updateExecutionWorld
		}
		if err := update(rawPlotTransform(n.world)); err != nil {
			return err
		}
	}
	if deferredParticleUpdate >= 0 {
		if err := n.origin.sampleCurrentControllers([]int32{deferredParticleUpdate}, n.source, id, op.Time); err != nil {
			return err
		}
	}

	if n.textureEffect() || n.dynamicLight() {
		return nil
	}
	if n.camera != nil && !n.replaced {
		n.updateCurrentCameraBound()
		return nil
	}
	if switcher := n.switchState; switcher != nil && switcher.flags&1 != 0 {
		return s.updateSelected(n, op)
	}
	if n.shape != nil || n.particle() || n.legacyParticle() {
		if n.skin != nil {
			bound, err := n.skinBound(s)
			if err == nil {
				n.bound = bound
			}
			return err
		}
		var local NIFBoundingSphere
		if n.legacyParticle() {
			data := n.geometryObserved
			if !n.effectSnapshot && n.geometry != nil {
				data = n.geometry.data
			}
			if data == nil {
				return unsupportedCurrent("CURRENT old Particle bound requires its actual Geometry B4")
			}
			var err error
			local, err = data.Bound()
			if err != nil {
				return err
			}
		} else if n.shape != nil {
			if data := n.shape.currentData; data != nil {
				var err error
				local, err = data.Bound()
				if err != nil {
					return err
				}
			} else {
				local = n.currentShape().Data.Bounds
			}
		} else {
			var err error
			local, err = runtime.LocalBound(n.occurrence)
			if err != nil {
				return err
			}
		}
		bound, err := lsystem.TransformSceneBound(lsystem.SceneBound{Center: [3]float32{local.Center.X, local.Center.Y, local.Center.Z}, Radius: local.Radius}, n.world, lsystem.DefinitionPrecision24)
		if err == nil {
			n.bound = bound
		}
		if err == nil && n.meshParticle() {
			mesh, ok := runtime.(CurrentMeshParticleRuntime)
			if !ok {
				return unsupportedCurrent("MeshSystem lacks its physical Node/Data bound receiver")
			}
			n.bound, err = mesh.MeshParticleWorldBound(n.occurrence)
			if err == nil {
				err = mesh.CompleteMeshParticleUpdate(n.occurrence, op.Time, op.Controllers)
			}
		}
		return err
	}
	if !n.replaced && n.record != nil && (currentNodeChildren(n.record.Type) || selectedBillboard) &&
		n.effectLifetime != nil && !n.effectSnapshot {

		size, err := currentAVChildSlotCount(n)
		if err != nil {
			return err
		}
		n.bound.Radius = 0
		for slot := 0; slot < size; slot++ {
			if object := n.children[slot]; object >= 0 {
				if !s.valid(object) {
					return fmt.Errorf("invalid CURRENT AV %d", object)
				}
				child := s.nodes[object]
				if op.VisitHidden || child.flags&1 == 0 {
					if err := s.updateAV(object, op, false); err != nil {
						return err
					}
					if child.bound.Radius != 0 {
						if n.bound.Radius == 0 {
							n.bound = child.bound
						} else {
							bound, err := lsystem.MergeSceneBounds(n.bound, child.bound, lsystem.DefinitionPrecision24)
							if err != nil {
								return err
							}
							n.bound = bound
						}
					}
				}
			}

			size, err = currentAVChildSlotCount(n)
			if err != nil {
				return err
			}
		}
		if selectedBillboard {

			return updateCurrentParentBound(n)
		}
		return nil
	}
	for slot := 0; slot < len(n.children); slot++ {
		if child := n.children[slot]; child >= 0 {
			if err := s.Update(child, op); err != nil {
				return err
			}
		}
	}
	return s.fold(id, op.VisitHidden)
}

func (s *CurrentTree) fold(id int, full bool) error {
	n := s.nodes[id]
	if switcher := n.switchState; switcher != nil && switcher.flags&1 != 0 {
		if err := n.checkCurrentSwitchSelection(); err != nil {
			return err
		}
		if child := n.selectedChild(); child >= 0 {
			n.bound = s.nodes[child].bound
		} else {
			n.bound.Radius = 0
		}
		return nil
	}
	if n.camera != nil && !n.replaced {
		n.updateCurrentCameraBound()
		return nil
	}
	if n.shape != nil || n.particle() || n.legacyParticle() || n.textureEffect() || n.dynamicLight() {
		return nil
	}
	b := lsystem.SceneBound{Center: n.bound.Center}
	hasChildren := false
	for _, child := range n.children {
		if child < 0 {
			continue
		}
		hasChildren = true
		v := s.nodes[child]
		if !full && v.flags&1 != 0 || v.bound.Radius == 0 {
			continue
		}
		if b.Radius == 0 {
			b = v.bound
		} else {
			var err error
			b, err = lsystem.MergeSceneBounds(b, v.bound, lsystem.DefinitionPrecision24)
			if err != nil {
				return err
			}
		}
	}
	if hasChildren && !n.replaced && n.record != nil && n.record.Type == "NiBillboardNode" {
		var err error
		b, err = lsystem.BillboardSceneBound(b, n.world.Translation, lsystem.DefinitionPrecision24)
		if err != nil {
			return err
		}
	}
	n.bound = b
	return nil
}
func (s *CurrentTree) updateAndParents(id int) error {
	return s.UpdateAndParents(id, CurrentUpdate{VisitHidden: true, Controllers: true})
}
func (s *CurrentTree) UpdateAndParents(id int, op CurrentUpdate) error {
	if err := s.Update(id, op); err != nil {
		return err
	}
	return s.RefreshParentBounds(id, op.VisitHidden)
}

func (s *CurrentTree) RefreshParentBounds(id int, visitHidden bool) error {
	if !s.valid(id) {
		return fmt.Errorf("invalid CURRENT bound source %d", id)
	}
	for id = s.nodes[id].parent; id >= 0; id = s.nodes[id].parent {
		if err := s.fold(id, visitHidden); err != nil {
			return err
		}
	}
	return nil
}

func (s *CurrentTree) Local(id int) (lsystem.DefinitionTransform, error) {
	if !s.valid(id) {
		return lsystem.DefinitionTransform{}, fmt.Errorf("invalid CURRENT AV %d", id)
	}
	return s.nodes[id].local, nil
}
func (s *CurrentTree) Parent(id int) (int, error) {
	if !s.valid(id) {
		return -1, fmt.Errorf("invalid CURRENT AV %d", id)
	}
	return s.nodes[id].parent, nil
}

func (s *CurrentTree) ClearParent(id int) error {
	if s == nil || !s.valid(id) {
		return errors.New("invalid CURRENT parent-clear target")
	}
	s.nodes[id].parent = -1
	return nil
}
func (s *CurrentTree) SetName(id int, name string) error {
	return s.SetNameCString(id, name, true)
}

func (s *CurrentTree) SetNameCString(id int, name string, present bool) error {
	if s == nil || !s.valid(id) || s.observation {
		return unsupportedCurrent("CURRENT SetName requires its live process-owned AV")
	}
	node := s.nodes[id]
	if node == nil || node.record == nil || node.effectSnapshot || node.replaced ||
		node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired ||
		node.nameOwner.manager == nil || currentAVNamespace(node) != s ||
		s.effects != nil && node.nameOwner.manager != s.effects.currentNames() {
		return unsupportedCurrent("CURRENT SetName has no live physical name destination")
	}
	return node.replacePhysicalName(currentNameLiteral(name, present))
}
func (s *CurrentTree) SetLocal(id int, value lsystem.DefinitionTransform) error {
	if !s.valid(id) {
		return fmt.Errorf("invalid CURRENT AV %d", id)
	}
	if err := lsystem.ValidateInstanceTransform(value); err != nil {
		return err
	}
	s.nodes[id].local = value
	return nil
}
func (s *CurrentTree) Bound(id int) (lsystem.SceneBound, error) {
	if !s.valid(id) {
		return lsystem.SceneBound{}, fmt.Errorf("invalid CURRENT AV %d", id)
	}
	return s.nodes[id].bound, nil
}

func (s *CurrentTree) Hidden(id int) (bool, error) {
	if s == nil || !s.valid(id) {
		return false, errors.New("CURRENT hidden query has no physical AV")
	}
	return s.nodes[id].flags&1 != 0, nil
}

func (s *CurrentTree) Hide(id int, hidden bool) error {
	if !s.valid(id) {
		return fmt.Errorf("invalid CURRENT AV %d", id)
	}
	s.nodes[id].flags &^= 1
	if hidden {
		s.nodes[id].flags |= 1
	}
	return nil
}

func (s *CurrentTree) Find(root int, name string) int {
	return s.findObject(root, name, false)
}

func (s *CurrentTree) findObject(root int, name string, palette bool) int {
	if !s.valid(root) {
		return -1
	}
	n := s.nodes[root]
	if palette && n.origin != nil && n.origin.effectSockets[n.source] {
		return -1
	}
	actual := ""
	if !n.replaced && n.record != nil {
		actual = n.record.Name
	}
	if !n.replaced && n.namePresent && actual == name {
		return root
	}
	for _, child := range n.children {
		if child >= 0 {
			if found := s.findObject(child, name, palette); found >= 0 {
				return found
			}
		}
	}
	return -1
}
func (s *CurrentTree) IsNode(id int) bool {
	if !s.valid(id) {
		return false
	}
	n := s.nodes[id]
	return !n.replaced && n.record != nil && (currentNodeChildren(n.record.Type) || n.record.Type == "NiBillboardNode" || n.switchState != nil)
}

func (s *CurrentTree) Attach(parent, child int, firstFree bool) error {
	if s != nil && s.shadowMaterialPending != nil {
		return unsupportedCurrent("CURRENT attachment must finish the pending Unit shadow material call")
	}
	if !s.IsNode(parent) || !s.valid(child) {
		return errors.New("invalid CURRENT attachment")
	}
	for id := parent; id >= 0; id = s.nodes[id].parent {
		if id == child {
			return errors.New("CURRENT attachment cycle")
		}
	}
	if s.nodes[parent].childStorageKnown {
		return s.attachCurrentAVChild(parent, child, firstFree)
	}

	n := s.nodes[child]
	owned := n.effectLifetime != nil
	if owned {
		if err := retainCurrentAV(n); err != nil {
			return err
		}
	}
	if err := s.Detach(child); err != nil {
		return err
	}
	target := s.nodes[parent]
	n.parent = parent
	if owned {
		if err := retainCurrentAV(n); err != nil {
			return err
		}
	}
	finish := func() error {
		if !owned {
			return nil
		}
		if err := retainCurrentAV(n); err != nil {
			return err
		}
		if err := releaseCurrentAV(n); err != nil {
			return err
		}
		return releaseCurrentAV(n)
	}
	if firstFree {
		for i, id := range target.children {
			if id < 0 {
				target.children[i] = child
				target.attachedSlot(i)
				return finish()
			}
		}
	}
	target.children = append(target.children, child)
	target.attachedSlot(len(target.children) - 1)
	return finish()
}

func (s *CurrentTree) Detach(child int) error {
	output, err := s.detachAVOutput(child)
	if err != nil {
		return err
	}
	if output != nil {
		return releaseCurrentAV(output)
	}
	return nil
}

func (s *CurrentTree) detachAVOutput(child int) (*plotCurrentAV, error) {
	if s != nil && s.shadowMaterialPending != nil {
		return nil, unsupportedCurrent("CURRENT detach must finish the pending Unit shadow material call")
	}
	if !s.valid(child) {
		return nil, errors.New("invalid CURRENT detach")
	}
	n := s.nodes[child]
	if life := n.effectLifetime; life != nil && life.terminal {
		return nil, unsupportedCurrent("CURRENT child has pending terminal release; finish its physical reference")
	}
	if n.parent < 0 {
		return nil, nil
	}
	old := s.nodes[n.parent]
	if old.childStorageKnown && old.record != nil && currentNodeChildren(old.record.Type) {
		output, err := detachCurrentNodeChild(old, n)
		if err != nil {
			return nil, err
		}
		if output == nil {
			return nil, errors.New("CURRENT parent lacks child slot")
		}
		return output, nil
	}
	for index, object := range old.children {
		if object < 0 {
			continue
		}
		if object != child {
			if old.childStorageKnown {
				candidate, err := currentAVChild(old, object)
				if err != nil {
					return nil, err
				}
				if err := retainCurrentAV(candidate); err != nil {
					return nil, err
				}
				if err := releaseCurrentAV(candidate); err != nil {
					return nil, err
				}
			}
			continue
		}
		if old.childStorageKnown || n.effectLifetime != nil {
			return detachCurrentAVChildAt(old, index)
		}
		n.parent = -1
		old.children[index] = -1
		if sw := old.switchState; sw != nil {
			sw.stamps[index] = 0
		}
		if index == len(old.children)-1 {
			old.children = old.children[:index]
			if sw := old.switchState; sw != nil {
				sw.stamps = sw.stamps[:index]
			}
		}
		return nil, nil
	}
	return nil, errors.New("CURRENT parent lacks child slot")
}

func (i *CurrentImport) Prepare() error {
	if i.tree.nodes[i.root].parent >= 0 {
		return errors.New("CURRENT Prepare requires a detached import")
	}
	old, wasSet := i.tree.owner, i.tree.ownerSet
	i.tree.owner, i.tree.ownerSet = plotIdentity(), false
	defer func() { i.tree.owner, i.tree.ownerSet = old, wasSet }()
	if err := i.tree.PrepareUnitProperties(i.root); err != nil {
		return err
	}
	if err := i.tree.RefreshLightScopes(i.root); err != nil {
		return err
	}
	return i.tree.Update(i.root, CurrentUpdate{VisitHidden: true, Controllers: true})
}
func (s *CurrentTree) World(id int) (lsystem.DefinitionTransform, error) {
	if !s.valid(id) {
		return lsystem.DefinitionTransform{}, fmt.Errorf("invalid CURRENT AV %d", id)
	}
	return s.nodes[id].world, nil
}
