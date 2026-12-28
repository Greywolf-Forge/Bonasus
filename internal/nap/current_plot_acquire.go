// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

type AcquiredPlotSource struct {
	Origin                  *CurrentImport
	Root                    int
	Reference               AssetRef
	Path                    string
	rootOwner               *CurrentAVSlot
	shadowOwner             *CurrentAVSlot
	contourPlacementStopped bool
	staticPlacementEntered  bool
	staticPlacementComplete bool
}

func (p *AcquiredPlotSource) RootReference() (CurrentAVReference, error) {
	if p == nil || p.rootOwner == nil {
		return CurrentAVReference{}, unsupportedCurrent("acquired Plot has no physical root owner")
	}
	return p.rootOwner.Borrow(), nil
}

func (p *AcquiredPlotSource) ReleaseRoot() error {
	if p == nil || p.rootOwner == nil {
		return unsupportedCurrent("acquired Plot has no physical root owner")
	}

	if p.shadowOwner != nil {
		if err := p.shadowOwner.Clear(); err != nil {
			return err
		}
	}
	return p.rootOwner.Clear()
}

func (a *CurrentAssets) NewPlotTree() (*CurrentTree, error) {
	if a == nil || a.issuer == nil || a.clock == nil {
		return nil, errors.New("uninitialized Plot asset owner")
	}
	tree := a.issuer.NewCurrentTree(a.clock)
	if tree == nil {
		return nil, errors.New("uninitialized Plot construction profile")
	}
	tree.graphicsRandom = a.graphicsRandom
	tree.pathBankProcess = a.pathBankProcess
	return tree, nil
}

func (p *AcquiredPlotSource) PlacePiece(piece *PlotPiece, placement lsystem.DefinitionTransform) (int, error) {
	if p == nil || p.Origin == nil || !p.Origin.tree.valid(p.Root) {
		return -1, errors.New("invalid acquired Plot occurrence")
	}
	if p.contourPlacementStopped {
		return -1, unsupportedCurrent("Plot ordinary contour has no completed placement continuation")
	}
	if p.staticPlacementEntered {
		if !p.staticPlacementComplete || piece == nil || !piece.Batch {
			return -1, unsupportedCurrent("Plot static placement has no completed flattening continuation")
		}
		return p.Origin.placePlotPieceAtPhase(p.Root, piece, placement, true, false)
	}
	return p.Origin.placePlotPieceAt(p.Root, piece, placement)
}

func (p *AcquiredPlotSource) PlaceStaticContour(placement lsystem.DefinitionTransform, name string, site func() (PlotContourSite, error)) error {
	if p == nil || p.Origin == nil || !p.Origin.tree.valid(p.Root) || p.staticPlacementEntered || p.contourPlacementStopped {
		return errors.New("invalid or already entered static Plot placement")
	}
	p.staticPlacementEntered = true
	if _, err := p.Origin.placePlotPieceAt(p.Root, nil, placement); err != nil {
		return err
	}
	ref, err := p.RootReference()
	if err != nil {
		return err
	}
	if err := ref.ForceContourNodes(name, site); err != nil {
		return err
	}
	p.staticPlacementComplete = true
	return nil
}

func (p *AcquiredPlotSource) PlaceContourPiece(piece *PlotPiece, placement lsystem.DefinitionTransform, name string, site func() (PlotContourSite, error)) (int, error) {
	if p == nil || p.Origin == nil || !p.Origin.tree.valid(p.Root) || p.staticPlacementEntered || p.contourPlacementStopped || piece != nil && piece.Batch {
		return -1, errors.New("invalid ordinary Plot contour placement")
	}
	p.contourPlacementStopped = true

	root, err := p.RootReference()
	if err != nil {
		return -1, err
	}
	if p.shadowOwner == nil {
		p.shadowOwner = new(CurrentAVSlot)
	}
	var selected CurrentAVReference
	if piece != nil && piece.detached {
		expected, err := p.Origin.RecordObject(piece.Object)
		if err != nil {
			return -1, err
		}
		selected, err = p.Origin.tree.AVReference(expected)
		if err != nil {
			return -1, err
		}
	}
	found, err := root.extractPlotChild("SHADOW", p.shadowOwner)
	if err != nil {
		return -1, err
	}
	if !selected.IsNull() {
		if !found || p.shadowOwner.Borrow() != selected {
			return -1, unsupportedCurrent("Plot Shadow extraction disagrees with its physical piece")
		}
	} else if found {
		return -1, unsupportedCurrent("Plot ordinary body has an unconsumed physical Shadow")
	}
	object, err := p.Origin.placePlotPieceAtPhase(p.Root, piece, placement, false, true)
	if err != nil {
		return -1, err
	}
	ref, err := p.Origin.tree.AVReference(object)
	if err != nil {
		return -1, err
	}
	if err := ref.ForceContourNodes(name, site); err != nil {
		return -1, err
	}
	if err := p.Origin.applyPlotPieceMaterial(object, piece); err != nil {
		return -1, err
	}
	p.contourPlacementStopped = false
	return object, nil
}

func (a *CurrentAssets) AcquirePlacedPlot(dst *CurrentTree, name string, pre *string) (result *AcquiredPlotSource, err error) {
	if a == nil || dst == nil || dst.effects != nil && dst.effects != a.issuer {
		return nil, errors.New("Plot acquisition requires its CURRENT destination and process issuer")
	}
	detachedOwner := dst.root < 0 && len(dst.nodes) == 0 && len(dst.imports) == 0
	path, selector, named := strings.Cut(name, "::")
	flags := uint32(0x24)
	if named {
		flags = 0x28
	}
	asset, err := a.Acquire(path, flags)
	if err != nil {
		return nil, err
	}
	if asset == nil || asset.Origin == nil {
		return nil, errors.New("required Plot acquisition returned no CURRENT")
	}
	local := new(CurrentAVSlot)
	var cloneTemporary *CurrentAVSlot
	pendingClear := false
	defer func() {
		if err != nil {
			err = abandonCurrentAssetSlots(err, pendingClear, cloneTemporary, local, asset.root)
		}
	}()
	ref, err := asset.RootReference()
	if err != nil {
		return nil, err
	}

	if err := local.Set(ref); err != nil {
		return nil, err
	}
	if err := asset.ReleaseRoot(); err != nil {
		pendingClear = true
		return nil, err
	}
	origin := asset.Origin
	if !named {
		origin.sourceRoot = local
	}
	if named {
		selected := origin.tree.findPlotObject(origin.root, selector)
		if selected < 0 {
			return nil, fmt.Errorf("%w: plot selector %q", fs.ErrNotExist, selector)
		}
		origin, err = origin.NativeClone(selected, a.clock, nil)
		if err != nil {
			return nil, err
		}
		cloned, err := origin.RootReference()
		if err != nil {
			return nil, err
		}
		if origin.tree.IsNode(origin.root) {

			if err := local.Set(cloned); err != nil {
				return nil, err
			}
			origin.sourceRoot = local
		} else {

			cloneTemporary = new(CurrentAVSlot)
			if err := cloneTemporary.Set(cloned); err != nil {
				return nil, err
			}
		}
	}
	if _, err := dst.AdoptCurrent(origin); err != nil {
		return nil, err
	}
	root := origin.root
	if named {
		node := dst.IsNode(root)

		if node {
			if err := dst.UpdateAndParents(root, CurrentUpdate{VisitHidden: true}); err != nil {
				return nil, err
			}
		}
		translation, err := namedPlotTranslation(pre)
		if err != nil {
			return nil, err
		}
		transform, err := dst.Local(root)
		if err != nil {
			return nil, err
		}
		transform.Translation = translation
		if err := dst.SetLocal(root, transform); err != nil {
			return nil, err
		}
		if !node {

			wrapper := dst.NewNode("")
			wrapperRef, err := dst.AVReference(wrapper)
			if err != nil {
				return nil, err
			}

			if err := local.Set(wrapperRef); err != nil {
				return nil, err
			}
			if err := dst.Attach(wrapper, root, false); err != nil {
				return nil, err
			}
			root = wrapper
			if detachedOwner {
				dst.root = wrapper
			}
		}
		if err := dst.UpdateAndParents(root, CurrentUpdate{VisitHidden: true}); err != nil {
			return nil, err
		}
		if cloneTemporary != nil {

			if err := cloneTemporary.Clear(); err != nil {
				pendingClear = true
				return nil, err
			}
		}
	}
	return &AcquiredPlotSource{Origin: origin, Root: root, Reference: asset.Reference, Path: path, rootOwner: local}, nil
}

func (a *CurrentAssets) AcquireDetachedPlot(name string, pre *string) (*AcquiredPlotSource, error) {
	if a == nil || a.issuer == nil {
		return nil, errors.New("uninitialized Plot asset owner")
	}
	return a.AcquirePlacedPlot(a.issuer.NewCurrentTree(a.clock), name, pre)
}

func (p *AcquiredPlotSource) Adopt(dst *CurrentTree) error {
	if p == nil || p.Origin == nil || dst == nil {
		return errors.New("invalid acquired Plot transfer")
	}
	if p.Origin.tree == dst {
		return nil
	}
	old := p.Origin.root
	if _, err := dst.AdoptCurrent(p.Origin); err != nil {
		return err
	}
	p.Root += p.Origin.root - old
	return nil
}

func (s *CurrentTree) findPlotObject(root int, name string) int {
	if !s.valid(root) {
		return -1
	}
	n := s.nodes[root]
	if !n.replaced && n.namePresent && n.record != nil && avASCIIName(n.record.Name) == avASCIIName(name) {
		return root
	}
	if s.IsNode(root) {
		for _, child := range n.children {
			if child >= 0 {
				if found := s.findPlotObject(child, name); found >= 0 {
					return found
				}
			}
		}
	}
	return -1
}

func (a *CurrentAssets) DescribePlacedPlot(source *AcquiredPlotSource, kfm string, sequence uint16) (*PlotModel, error) {
	if a == nil || source == nil || source.Origin == nil || source.Origin.tree.effects != a.issuer {
		return nil, errors.New("Plot description requires its acquired CURRENT owner")
	}
	rig, err := source.describe(a.cached[source.Path])
	if err != nil {
		return nil, err
	}
	model := &PlotModel{Body: rig, BodyRef: source.Reference, BodyPath: source.Path, bindingRig: source.Origin.rig}
	return model.bindPlotAction(a.catalog, kfm, sequence)
}

func (a *CurrentAssets) BindPlotAction(model *PlotModel, kfm string, sequence uint16) error {
	if a == nil || model == nil || model.bindingRig == nil {
		return errors.New("Plot action requires its acquired SOURCE namespace")
	}
	_, err := model.bindPlotAction(a.catalog, kfm, sequence)
	return err
}

func (p *AcquiredPlotSource) describe(entry *CurrentAsset) (*Rig, error) {
	i := p.Origin
	s := i.tree
	if !s.valid(p.Root) {
		return nil, errors.New("acquired Plot lost its CURRENT root")
	}
	size := len(i.rig.geometry.Walk.Records)
	if entry != nil && (entry.Origin == nil || entry.Origin.rig != i.rig) {
		entry = nil
	}
	objects := make(map[int]int)
	var order []int
	var visit func(int) error
	visit = func(id int) error {
		if !s.valid(id) {
			return errors.New("invalid acquired Plot child")
		}
		if _, seen := objects[id]; seen {
			return errors.New("repeated acquired Plot AV")
		}
		n := s.nodes[id]
		record := n.source
		if n.origin == nil && s.IsNode(id) && n.record.Type == "NiNode" {
			record = size
			size++
			entry = nil
		} else if n.origin != i || record < 0 || record >= len(i.rig.geometry.Walk.Records) || n.replaced {
			return unsupportedCurrent("acquired Plot description crosses its actual import")
		}
		if entry != nil {
			if ids := i.records[record]; len(ids) != 1 || ids[0] != id {
				entry = nil
			}
		}
		objects[id] = record
		order = append(order, id)
		for _, child := range n.children {
			if child >= 0 {
				if err := visit(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(p.Root); err != nil {
		return nil, err
	}
	root := objects[p.Root]
	var layout *plotRecordLayout
	if entry != nil {
		if last := entry.plotLayouts[root].Value(); last.matches(s, order, objects) {
			layout = last
		}
	}
	g := *i.rig.geometry
	g.Shapes = nil
	rig := *i.rig
	rig.geometry = &g
	rig.shapes, rig.skins = nil, nil
	rig.plotLayout = layout
	if layout != nil {
		g.Walk.Records = layout.records
		rig.graph, rig.order, rig.billboards = layout.graph, layout.order, layout.billboards
	} else {

		g.Walk.Records = make([]NIFRecordRange, size)
		copy(g.Walk.Records, i.rig.geometry.Walk.Records)
		for id := range g.Walk.Records {
			if g.Walk.Records[id].Local != nil {
				g.Walk.Records[id].Local = nil
				g.Walk.Records[id].References = nil
			}
		}
		rig.order = make([]int, 0, len(order))
		rig.billboards = false
	}

	materials := make(map[*NIFMaterialPropertyRaw]*NIFMaterialPropertyRaw)
	textures := make(map[*NIFTexturingPropertyRaw]*NIFTexturingPropertyRaw)
	for _, id := range order {
		n := s.nodes[id]
		index := objects[id]
		if layout == nil {
			record := s.projectPlotRecord(id, index, objects)
			g.Walk.Records[index] = record
			rig.billboards = rig.billboards || record.BillboardMode != nil
			rig.order = append(rig.order, index)
		}
		if n.shape != nil {
			shape := n.currentShape()
			record := &g.Walk.Records[index]
			shape.Object, shape.Name, shape.LocalTranslation = uint32(index), record.Name, record.Local.Translation
			if controls := i.controls; controls != nil {
				if material := controls.Pose.materials[shape.materialID]; material != nil && shape.Material != nil {
					if materials[material] == nil {
						value := *material
						materials[material] = &value
					}
					shape.Material = materials[material]
				}
				if texture := controls.Pose.textures[shape.texturingID]; texture != nil && shape.Texturing != nil {
					if textures[texture] == nil {
						value := *texture
						value.Textures = slices.Clone(texture.Textures)
						textures[texture] = &value
					}
					shape.Texturing = textures[texture]
				}
			}
			skin, err := i.describeCurrentSkin(n, &shape)
			if err != nil {
				return nil, err
			}
			rig.shapes = append(rig.shapes, shape)
			rig.skins = append(rig.skins, skin)
			g.Shapes = append(g.Shapes, Shape{Object: shape.Object, Name: shape.Name, Data: shape.Data})
		}
	}
	g.Walk.Roots = []NIFRawReference{{Role: "root[0]", Value: int32(root)}}
	if layout == nil {
		var err error
		rig.graph, err = sourceGraph(g.Walk.Records)
		if err != nil {
			return nil, err
		}
		if entry != nil {
			entry.rememberPlotLayout(root, s, order, &rig)
		}
	}
	return &rig, nil
}
