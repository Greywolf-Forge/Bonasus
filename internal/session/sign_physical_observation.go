//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type MapSignNodeObservation struct {
	Object, Parent int
	References     uint32
	Local          lsystem.DefinitionTransform
}

type MapSignMaterialObservation struct {
	Object   int
	Source   string
	Emissive [3]float32
}

type MapSignPhysicalObservation struct {
	Ref                                                                MapSignRef
	Value                                                              MapSignValue
	Initialized, Assembled, ConstructorLocalsReleased                  bool
	Model, Billboard, Art, Font                                        MapSignNodeObservation
	BillboardIsBillboardNode                                           bool
	BillboardMode                                                      uint16
	ModelFirstChild, Marker, FontChildSlots                            int
	PlotPoint                                                          [3]float32
	OwnerColor                                                         [4]float32
	ArtPath                                                            string
	SpatialMember, SpatialOwnerCurrent, DescriptorMatchesEntry         bool
	SpatialCount                                                       uint32
	ImportedDrawObjects, ImportedWithoutMaterial, GeneratedFontObjects int
	OtherGeneratedObjects                                              int
	Materials                                                          []MapSignMaterialObservation
}

func ObserveMapSignPhysical(p gamecore.Provider, ref MapSignRef) (out MapSignPhysicalObservation, err error) {
	h, err := mapSignOwner(p)
	if err != nil {
		return out, err
	}
	value, err := h.signs.read(ref)
	if err != nil {
		return out, err
	}

	spatial, err := h.borrowEntitySpatialForObservation()
	if err != nil {
		return out, err
	}
	var record *mapSignRecord
	for _, row := range h.signs.records {
		if row == nil {
			return out, errors.New("Sign observation reached a NULL committed slot")
		}
		if row.ref == ref {
			if record != nil {
				return out, errors.New("Sign observation found repeated record identity")
			}
			record = row
		}
	}
	if record == nil {
		return out, errors.New("Sign observation lost its committed record")
	}
	if err = record.checkPhysical(); err != nil {
		return out, err
	}
	physical, model := &record.physical, &record.physical.model
	text, actual := physical.text.(*gfc.FFontText)
	if !actual || text == nil || model.tree == nil {
		return out, errors.New("Sign observation requires its actual FFontText and CURRENT namespace")
	}
	tree := model.tree
	readNode := func(borrow nap.CurrentAVReference) (node MapSignNodeObservation, failure error) {
		owner, object, failure := borrow.Resolve()
		if failure != nil {
			return node, failure
		}
		if owner != tree {
			return node, errors.New("Sign observation reached a foreign CURRENT namespace")
		}
		node.Object = object
		node.Parent, failure = tree.Parent(object)
		if failure != nil {
			return node, failure
		}
		node.Local, failure = tree.Local(object)
		if failure != nil {
			return node, failure
		}
		node.References, failure = borrow.ReferenceCount()
		return node, failure
	}
	out.Ref, out.Value = ref, value
	out.Initialized, out.Assembled = physical.initialized, model.assembled
	out.ConstructorLocalsReleased = model.argument.Borrow().IsNull() &&
		model.constructorLocal.Borrow().IsNull() && model.asset == nil && model.acquireCleanup == nil
	out.Model, err = readNode(model.owner.Borrow())
	if err != nil {
		return out, err
	}
	billboardBorrow := model.billboard.Borrow()
	out.Billboard, err = readNode(billboardBorrow)
	if err != nil {
		return out, err
	}
	out.BillboardIsBillboardNode, err = billboardBorrow.IsBillboardNode()
	if err != nil {
		return out, err
	}
	out.BillboardMode, err = billboardBorrow.BillboardMode()
	if err != nil {
		return out, err
	}
	out.ModelFirstChild, err = tree.Child(out.Model.Object, 0)
	if err != nil {
		return out, err
	}
	art, err := tree.Child(out.Billboard.Object, 0)
	if err != nil {
		return out, err
	}
	artBorrow, err := tree.AVReference(art)
	if err != nil {
		return out, err
	}
	out.Art, err = readNode(artBorrow)
	if err != nil {
		return out, err
	}
	fontBorrow, err := text.Root()
	if err != nil {
		return out, err
	}
	out.Font, err = readNode(fontBorrow)
	if err != nil {
		return out, err
	}
	out.Marker = tree.Find(art, "StrategyTextMarker")
	if !tree.IsNode(out.Marker) {
		return out, errors.New("Sign observation lacks its actual StrategyTextMarker")
	}
	out.FontChildSlots, err = tree.ChildSlotCount(out.Font.Object)
	if err != nil {
		return out, err
	}
	out.PlotPoint, err = record.query.point()
	if err != nil {
		return out, err
	}
	if value.Owner == -1 {
		out.OwnerColor = [4]float32{0, 0, 0, 1}
	} else {
		out.OwnerColor, err = record.query.primaryColor()
		if err != nil {
			return out, err
		}
	}
	out.ArtPath, err = interfaceArtPath(p, h, "INTERFACE_STRATEGY_BAR_MODEL")
	if err != nil {
		return out, err
	}
	out.SpatialCount = spatial.Count()
	out.SpatialMember = spatial.Contains(physical.spatial)
	out.SpatialOwnerCurrent = physical.spatialOwner == spatial
	out.DescriptorMatchesEntry = physical.spatial != nil && physical.fields.Descriptor != nil &&
		physical.spatial.Model() == record && physical.spatial.Descriptor() == physical.fields.Descriptor

	err = tree.VisitCurrentDrawObjects(art, func(item nap.CurrentDrawObject) error {
		if item.View.Import < 0 {
			if tree.VisibleFrom(out.Font.Object, item.Object) {
				out.GeneratedFontObjects++
			} else {
				out.OtherGeneratedObjects++
			}
			return nil
		}
		out.ImportedDrawObjects++
		property, present, e := tree.LocalPropertyReference(item.Object, "NiMaterialProperty")
		if e != nil {
			return e
		}
		if !present {
			out.ImportedWithoutMaterial++
			return nil
		}
		material, e := property.Material()
		if e != nil {
			return e
		}
		out.Materials = append(out.Materials, MapSignMaterialObservation{
			Object: item.Object, Source: item.Source,
			Emissive: [3]float32{material.Emissive.X, material.Emissive.Y, material.Emissive.Z},
		})
		return nil
	})
	if err != nil {
		return out, err
	}
	return out, record.query.check()
}
