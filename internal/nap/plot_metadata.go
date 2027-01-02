// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/lsystem"
)

type PlotMetadata struct {
	*CurrentTree
	metadataTree  *CurrentTree
	sourceOwner   *PlotMetadata
	sourceLineage *plotCurrentSourceLineage
	source        *Rig
	contours      []PlotContourRegistration
	aligned       []currentAlignment
	cuts          *PlotCutRegistration
	bounds        PlotCurrentBounds
	phase         uint8
	deform        currentPlotContourDeform
	referenceZ    float32
	attach        *CurrentAttachServices
	diagnostics   []string
	actorSchedule []CurrentActorView
	publication   *plotCurrentPublication
}

type plotCurrentAV struct {
	geometryProperties *currentPropertyStateSlot
	particleLifetime   *currentParticleSystemLifetime
	controller         *currentTimeController
	collision          *currentCollisionData
	record             *NIFRecordRange
	nameOwner          currentNameOwner
	origin             *CurrentImport
	drawOrigin         *CurrentImport
	occurrence         int
	source, parent     int
	children           []int
	local, world       lsystem.DefinitionTransform
	bound              lsystem.SceneBound
	localNodeBound     lsystem.SceneBound
	shape              *RestShape
	skin               *CurrentSkinInstance
	skinSlot           *currentGeometrySkinSlot
	shader             *CurrentGeometryShader
	geometryObserved   *CurrentGeometryData
	geometry           *currentGeometryLifetime
	plotSourceDraw     *plotGeometryDrawBinding
	switchState        *currentSwitch
	lod                *currentLODState
	replacement        int
	environment        currentEnvironmentScope
	effectIdentity     EffectIdentity
	effectLifetime     *currentEffectLifetime
	effectProvenance   *currentEffectProvenance
	effectExclusions   []int
	effectLinks        *currentEffectLinkList
	effectTargets      []*plotCurrentAV
	lightBinding       currentLightBinding
	rootSun            *CurrentLightCapture
	capturedLights     []*CurrentLightCapture
	extras             currentExtraList
	unitProperties     *currentUnitProperties
	texture            *currentTextureEffect
	camera             *CurrentCameraState
	billboard          currentBillboardState

	legacyMeshTime      uint32
	effectState         uint32
	sortMode            int32
	childCapacity       uint16
	childGrow           uint16
	childCount          uint16
	flags               uint16
	legacyMeshTimeKnown bool
	legacyMeshC4        uint8
	namePresent         bool
	childStorageKnown   bool
	replaced            bool
	localLights, lights CurrentLightScope
	hasLocalLights      bool
	effectEnabled       bool
	effectLinksObserved bool
	effectSnapshot      bool
}

type PlotContourRegistration struct {
	Object, Source int
	World          lsystem.DefinitionTransform
	*PlotContourGeometry
	contourRecord          *CurrentContourRecordState
	physicalDeformComplete bool
	draw                   *plotGeometryDrawBinding
}

func (s *PlotMetadata) CutTrees() *PlotCutRegistration {
	if s == nil {
		return nil
	}
	return s.cuts
}

func (m *PlotModel) HasRetainedContour() bool {
	if m == nil || m.Body == nil {
		return false
	}
	records := m.Body.geometry.Walk.Records
	for _, id := range m.Body.order {
		for _, token := range plotExtraActions(records[id], records) {
			switch avASCIIName(token) {
			case "contourgeometry", "contourgeometryusez":
				return true
			case "contournode", "contourtiltnode":
				if records[id].Type == "NiNode" {
					return true
				}
			}
		}
	}
	return false
}

func plotIdentity() lsystem.DefinitionTransform {
	return lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
}

func newPlotMetadata(r *Rig) (*PlotMetadata, string, error) {
	if r == nil || len(r.geometry.Walk.Roots) != 1 {
		return nil, "Plot metadata requires one source root", nil
	}
	walk := &r.geometry.Walk
	s := &PlotMetadata{source: r, CurrentTree: &CurrentTree{clock: new(InlineTimeCache), root: int(walk.Roots[0].Value), owner: plotIdentity(), nodes: make([]*plotCurrentAV, len(walk.Records))}}
	s.metadataTree = s.CurrentTree
	s.sourceOwner = s
	origin := &CurrentImport{identity: newCurrentImportIdentity(), tree: s.CurrentTree, rig: r, root: s.root}
	s.imports = append(s.imports, origin)
	extraObjects := make(map[int]*CurrentExtraData)
	for _, id := range r.order {
		record := walk.Records[id]
		if id != s.root && (avASCIIName(record.Name) == "sound" || avASCIIName(record.Name) == "effects") {
			return nil, "Plot SOURCE marker detach", nil
		}
		switch record.Type {
		case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiTriShape", "NiTriStrips":
		default:
			return nil, "Plot metadata CURRENT " + record.Type, nil
		}
		if pending, e := plotSourceControllers(record, walk.Records); pending != "" || e != nil {
			return nil, pending, e
		}
		n := &plotCurrentAV{record: &walk.Records[id], namePresent: record.Name != "", origin: origin, source: id, parent: r.graph[id].parent, local: cityTRS(record.Local), world: plotIdentity(), flags: record.Flags}

		n.effectLinks, n.effectLinksObserved = currentEmptyNodeEffects, true
		n.extras = loadCurrentExtras(r, id, extraObjects)
		n.shader = loadGeometryShader(&record)
		for _, ref := range record.References {
			if strings.HasPrefix(ref.Role, "effect[") {
				if ref.Value < -1 {
					return nil, "", errors.New("invalid negative Plot metadata effect reference")
				}
				if ref.Value >= 0 {
					return nil, "Plot metadata requires constructed effect links", nil
				}
			}
			if strings.HasPrefix(ref.Role, "child[") {
				n.children = append(n.children, int(ref.Value))
			}
		}
		s.nodes[id] = n
	}
	geometryData := make(map[int32]*CurrentGeometryData)
	for i, shape := range r.shapes {
		if r.skins[i] != nil {
			return nil, "Plot metadata CURRENT Skin bounds", nil
		}
		v, err := retainCurrentGeometry(r, &walk.Records[shape.Object], shape, geometryData)
		if err != nil {
			return nil, "", err
		}
		s.nodes[shape.Object].shape = &v
	}
	if e := s.update(s.root, true); e != nil {
		return nil, "", e
	}
	return s, "", nil
}

func (s *PlotMetadata) registerCut(id int, kind func() (uint32, error)) error {
	n := s.nodes[id]
	b := n.bound
	if b.Radius < 1 {
		b.Center, b.Radius = n.world.Translation, 50
	}
	for _, value := range []float32{b.Center[0], b.Center[1], b.Radius} {
		if !finite32(value) {
			return errors.New("nonfinite Plot CutTree CURRENT")
		}
	}

	if kind == nil {
		return unsupportedCurrent("common CutTree requires its physical model kind receiver")
	}
	k, err := kind()
	if err != nil {
		return err
	}
	if s.cuts == nil {
		s.cuts = &PlotCutRegistration{source: [2]*Rig{s.source}, hidden: [2]map[int]bool{make(map[int]bool)}}
	}
	s.cuts.circles = append(s.cuts.circles, &lsystem.Circle{Center: [2]float32{b.Center[0], b.Center[1]}, Radius: b.Radius, Kind: k})
	if s.cuts.hidden[0] == nil {
		s.cuts.hidden[0] = make(map[int]bool)
	}
	s.cuts.hidden[0][id] = true
	n.flags |= 1
	return nil
}

func (s *PlotMetadata) replaceGeometry(id int, useZ bool) (int, string, error) {
	return s.replaceGeometryWith(id, useZ, currentMetadataWalk{})
}

func (s *PlotMetadata) replaceGeometryWith(id int, useZ bool, call currentMetadataWalk) (int, string, error) {
	if !s.valid(id) {
		return id, "", errors.New("contour replacement reached an absent CURRENT object")
	}
	old := s.nodes[id]
	if old.replaced && !call.common {
		return id, "", nil
	}
	if old.shape == nil {

		for slot := 0; slot < len(old.children); slot++ {
			if child := old.children[slot]; child >= 0 {
				if _, pending, e := s.replaceGeometryWith(child, useZ, call); pending != "" || e != nil {
					return id, pending, e
				}
			}
		}
		return id, "", nil
	}
	if call.common || s.source == nil {

		if s.contours == nil {
			s.contours = make([]PlotContourRegistration, 0)
		}
		for _, row := range s.contours {
			if row.Object == id {
				return id, "", nil
			}
		}
		if old.shape.contourData().Vertices == nil {
			s.diagnostics = append(s.diagnostics, fmt.Sprintf("Contour error: input verts null! (object #%d %q)", id, old.shape.Name))
			return id, "", nil
		}
	} else if old.parent < 0 {
		return id, "Plot contour replacement requires its BODY attachment owner", nil
	}
	if s.source == nil {
		return s.replacePhysicalContour(id, useZ, call)
	}

	if old.origin == nil || old.origin.rig == nil {
		return id, "contour replacement lacks its physical property source", nil
	}
	copySource := old.currentShape()
	if e := old.origin.rig.copyPlotProperties(&copySource, old.source); e != nil {
		return id, "", e
	}
	geometry, e := CopyPlotContourGeometry(copySource, useZ)
	if e != nil {
		return id, "", e
	}

	n := &plotCurrentAV{record: old.record, origin: old.origin, source: old.source, parent: -1, local: old.local, world: plotIdentity(), flags: 0x10, shape: &geometry.Shape, replaced: true}

	n.local.Scale = math.Float32frombits(math.Float32bits(n.local.Scale) & 0x7fffffff)
	newID := len(s.nodes)
	s.nodes = append(s.nodes, n)
	old.replacement = newID + 1

	savedOwner, savedOwnerSet := s.owner, s.ownerSet
	s.owner, s.ownerSet = plotIdentity(), false
	e = s.update(newID, true)
	s.owner, s.ownerSet = savedOwner, savedOwnerSet
	if e != nil {
		return id, "", e
	}
	parentID := old.parent
	if parentID < 0 {
		return id, "common contour replacement requires its reached BODY attachment owner", nil
	}
	parent := s.nodes[parentID]
	found := false
	for i, child := range parent.children {
		if child == id {
			parent.children[i] = -1

			if i == len(parent.children)-1 {
				parent.children = parent.children[:i]
			}
			found = true
			break
		}
	}
	if !found {
		return id, "", errors.New("Plot replacement source is not attached to its owner")
	}
	old.parent, n.parent = -1, parentID
	inserted := false
	for i, child := range parent.children {
		if child < 0 {
			parent.children[i], inserted = newID, true
			break
		}
	}
	if !inserted {
		parent.children = append(parent.children, newID)
	}
	if e := s.RefreshLightScopes(parentID); e != nil {
		return id, "", e
	}
	if e := s.updateAndParents(parentID); e != nil {
		return id, "", e
	}
	geometry.RegisterWorld(n.world, s.referenceZ)
	s.contours = append(s.contours, PlotContourRegistration{Object: newID, Source: old.source, World: n.world, PlotContourGeometry: geometry})
	return newID, "", nil
}

type currentMetadataWalk struct {
	root                    int
	mask                    uint32
	kind                    func() (uint32, error)
	attach                  *CurrentAttachServices
	attachRoot              func() int
	common                  bool
	attachments             *[]CurrentAttachment
	prepare                 func(int) error
	reference               func() (float32, error)
	publish                 func(previous, replacement *plotCurrentAV)
	initializeContourRecord func(*CurrentContourRecordState) error
}

func (s *PlotMetadata) register(id int) (string, error) {
	return s.registerWithContourInitializer(id, nil)
}

func (s *PlotMetadata) registerWithContourInitializer(id int, initialize func(CurrentContourRecordInitialization) error) (string, error) {
	return s.registerMetadata(id, currentMetadataWalk{
		root: s.root, mask: 15, kind: func() (uint32, error) { return 1, nil }, attach: s.attach,
		initializeContourRecord: currentPlotContourInitializer(initialize),
	})
}

func (s *PlotMetadata) registerMetadata(id int, call currentMetadataWalk) (string, error) {
	if !s.valid(id) {
		return "", errors.New("metadata reached an absent CURRENT child")
	}
	n := s.nodes[id]

	for slot := 0; slot < len(n.children); slot++ {
		if child := n.children[slot]; child >= 0 {
			if pending, e := s.registerMetadata(child, call); pending != "" || e != nil {
				return pending, e
			}
		}
	}
	for slot := 0; ; slot++ {
		n = s.nodes[id]
		if !call.common && (n.replaced || n.origin == nil) {
			return "", nil
		}
		if n.extras.issue != "" {
			return n.extras.issue, nil
		}
		if slot >= len(n.extras.slots) {
			break
		}
		r := n.extras.slots[slot]
		if r == nil || r.kind != "NiStringExtraData" {
			continue
		}
		var pending string
		var e error

		for _, token := range plotActionWords(nil, r.value.Text) {
			switch avASCIIName(token) {
			case "cuttree":
				if call.mask&1 != 0 {
					e = s.registerCut(id, call.kind)
				}
			case "contourgeometry", "contourgeometryusez":
				if call.mask&2 != 0 {
					id, pending, e = s.replaceGeometryWith(id, avASCIIName(token) == "contourgeometryusez", call)
				}
			case "contournode", "contourtiltnode":
				if call.mask&4 != 0 {
					s.aligned = append(s.aligned, currentAlignment{object: id, followNormal: avASCIIName(token) == "contourtiltnode", clampToWater: true})
				}
			default:
				if strings.HasPrefix(avASCIIName(token), "attach:") {
					if call.mask&8 != 0 {
						if call.attach == nil && !call.common {
							pending = "Plot metadata " + token
						} else {
							var result CurrentAttachment
							body := call.root
							if call.attachRoot != nil {
								body = call.attachRoot()
							}
							result, e = s.attachMetadata(body, token, call.attach, call.attachments)
							if result.Ignored != "" {
								s.diagnostics = append(s.diagnostics, result.Ignored)
							}
						}
					}
				} else if !call.common {
					pending = "Plot metadata " + token
				}
			}
			if e != nil || pending != "" {
				return pending, e
			}
		}
	}
	return "", nil
}

func (m *PlotModel) RegisterPlacedMetadata(placement, owner lsystem.DefinitionTransform) (*PlotMetadata, string, error) {
	if m == nil || m.Freeze != nil {
		return nil, "Plot metadata requires a direct BODY", nil
	}
	s, pending, e := newPlotMetadata(m.Body)
	if e != nil || pending != "" {
		return s, pending, e
	}
	local, e := m.pieceLocal(nil, s.root, placement)
	if e != nil {
		return s, "", e
	}
	s.owner, s.ownerSet, s.nodes[s.root].local = owner, true, local
	s.referenceZ = owner.Translation[2]
	if e := s.update(s.root, false); e != nil {
		return s, "", fmt.Errorf("placed Plot CURRENT: %w", e)
	}
	s.bounds.Selected = s.nodes[s.root].bound
	pending, e = s.register(s.root)
	if pending == "" && e == nil {
		s.phase = plotRegistered
	}
	return s, pending, e
}

func RegisterCurrentPlotMetadata(tree *CurrentTree, referenceZ float32, attach *CurrentAttachServices) (*PlotMetadata, string, error) {
	s, err := NewCurrentPlotMetadata(tree, referenceZ, attach)
	if err != nil {
		return nil, "", err
	}
	pending, err := s.Register()
	return s, pending, err
}

func NewCurrentPlotMetadata(tree *CurrentTree, referenceZ float32, attach *CurrentAttachServices) (*PlotMetadata, error) {
	if tree == nil || !tree.valid(tree.root) {
		return nil, errors.New("missing Plot CURRENT")
	}
	s := &PlotMetadata{CurrentTree: tree, metadataTree: tree, referenceZ: referenceZ, attach: attach}
	s.sourceOwner = s
	return s, nil
}
func (s *PlotMetadata) validMetadataTree() bool {
	return s != nil && s.metadataTree != nil && s.CurrentTree == s.metadataTree
}

func (s *PlotMetadata) Register() (string, error) {
	return s.RegisterWithContourInitializer(nil)
}

func (s *PlotMetadata) RegisterWithContourInitializer(initialize func(CurrentContourRecordInitialization) error) (string, error) {
	if !s.validMetadataTree() || s.phase != 0 {
		return "", errors.New("Plot metadata already registered")
	}
	s.bounds.Selected = s.nodes[s.root].bound
	pending, err := s.registerWithContourInitializer(s.root, initialize)
	if pending == "" && err == nil {
		s.phase = plotRegistered
	}
	return pending, err
}
