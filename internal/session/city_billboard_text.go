//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/native32"
	"bonasusx5/internal/presentation"
)

type cityBillboardTextCall struct {
	color         [4]float32
	nameScale     float32
	pendingGFC    *gfc.GFCText
	pendingBitmap *cityBitmapTextCall
	byteSource    *native32.Allocation
	property      nap.CurrentPropertyReference
}

func (h *services) setupCityBillboardTexts(p gamecore.Provider, b *cityBillboardRuntime, style presentation.CityBarStyle) (err error) {
	if h == nil || b == nil || !b.setupEntered || b.model.tree == nil ||
		b.generatedCall == nil || !b.generatedCall.complete {
		return errors.New("City text lacks its reached Billboard/display owner")
	}
	if b.failure != nil {
		return b.failure
	}
	if b.textCall != nil {
		return errors.New("City Billboard text construction already entered")
	}
	b.textCall = new(cityBillboardTextCall)
	defer func() {
		if err != nil {
			err = b.fail(err)
		}
	}()

	scale, err := h.miscArtScale(p, "CITY_BILLBOARDS")
	if err != nil {
		return err
	}

	if scale < 0 {
		return b.constructGFCBillboardText(&b.nameGFC)
	}
	if err = h.constructBitmapBillboardText(p, b, &b.nameText); err != nil {
		return err
	}
	if err = b.moveBitmapText(b.nameText, b.markers[presentation.CityNameMarker]); err != nil {
		return err
	}
	root, err := b.nameText.Root()
	if err != nil {
		return err
	}
	b.textCall.nameScale = style.Text[presentation.CityNameMarker]
	if err = root.StoreMeshUpdateLocalScale(b.textCall.nameScale); err != nil {
		return err
	}

	if err = h.constructBitmapBillboardText(p, b, &b.populationText); err != nil {
		return err
	}
	if err = b.moveBitmapText(b.populationText, b.markers[presentation.CityPopulationMarker]); err != nil {
		return err
	}
	if err = storeBitmapTextScale(b.populationText, style.Text[presentation.CityPopulationMarker]); err != nil {
		return err
	}
	if err = b.newTextProperty(h.graphicsAssets, "NiZBufferProperty", 0x000f); err != nil {
		return err
	}
	root, err = b.populationText.Root()
	if err != nil {
		return err
	}
	if err = b.attachTextProperty(root); err != nil {
		return err
	}
	root, err = b.populationText.Root()
	if err != nil {
		return err
	}
	tree, object, err := root.Resolve()
	if err != nil {
		return err
	}
	if err = tree.PrepareUnitProperties(object); err != nil {
		return err
	}

	scale, err = h.miscArtScale(p, "CITY_BILLBOARDS")
	if err != nil {
		return err
	}
	if scale < 0 {
		return b.constructGFCBillboardText(&b.productionGFC)
	}
	if err = h.constructBitmapBillboardText(p, b, &b.productionText); err != nil {
		return err
	}
	if err = b.moveBitmapText(b.productionText, b.markers[presentation.CityProductionMarker]); err != nil {
		return err
	}
	if err = storeBitmapTextScale(b.productionText, b.textCall.nameScale); err != nil {
		return err
	}
	if err = h.constructBitmapBillboardText(p, b, &b.iconsText); err != nil {
		return err
	}
	if err = b.moveBitmapText(b.iconsText, b.markers[presentation.CityIconsMarker]); err != nil {
		return err
	}
	if err = storeBitmapTextScale(b.iconsText, style.Text[presentation.CityIconsMarker]); err != nil {
		return err
	}
	if err = b.finishTextGraph(h.graphicsAssets); err != nil {
		return err
	}
	if err = h.finishCityBillboardSetup(p, b); err != nil {
		return err
	}

	if b.textCall.byteSource != nil {
		if err = b.textCall.byteSource.Release(); err != nil {
			return err
		}
		b.textCall.byteSource = nil
	}
	return nil
}

func (h *services) constructBitmapBillboardText(p gamecore.Provider, b *cityBillboardRuntime, slot **gfc.FFontText) error {
	if b == nil || b.textCall == nil || b.textCall.pendingBitmap != nil || slot == nil || *slot != nil {
		return errors.New("City bitmap text lacks its fresh wrapper/caller slot")
	}
	*slot = gfc.AllocateFFontText()
	font, err := h.borrowGameFont(p)
	if err != nil {
		return err
	}
	if err = (*slot).Initialize(b.model.tree, font); err != nil {
		return err
	}
	return b.assignInitialBitmapText(slot, font)
}

type cityBitmapTextCall struct {
	font     *gfc.FFont
	wide     fstring.WideSlot
	narrow   *fstring.WideNarrowPointerCall
	argument fstring.WideData
	units    []uint16
	release  *fstring.WideReleaseCall
}

func (b *cityBillboardRuntime) assignInitialBitmapText(slot **gfc.FFontText, font *gfc.FFont) error {
	call := b.textCall
	frame := &cityBitmapTextCall{font: font}
	call.pendingBitmap = frame
	if call.byteSource == nil {
		var err error
		call.byteSource, err = native32.NewAllocation(16)
		if err != nil {
			return err
		}

		if err = call.byteSource.WriteAt(0, []byte{
			0x20, 0, 0, 0, 0x49, 0x6d, 0x70, 0x72, 0x6f, 0x70, 0x65, 0x72, 0x6c, 0x79, 0x20, 0x66,
		}); err != nil {
			return err
		}
	}
	var err error
	frame.narrow, err = font.NewNarrowStringCall(&frame.wide, call.byteSource, 0)
	if err != nil {
		return err
	}
	if err = frame.narrow.Run(); err != nil {
		return err
	}
	frame.argument = frame.wide.Data
	frame.units, err = frame.argument.ReadCString()
	if err != nil {
		return err
	}
	if err = (*slot).Assign(frame.units, false); err != nil {
		return err
	}

	frame.release, err = font.NewWideStringRelease(frame.argument)
	if err != nil {
		return err
	}
	if err = frame.release.Run(); err != nil {
		return err
	}
	if err = (*slot).SetCompanionColor(call.color); err != nil {
		return err
	}
	call.pendingBitmap = nil
	return nil
}

func (b *cityBillboardRuntime) constructGFCBillboardText(slot **gfc.GFCText) error {
	if slot == nil || *slot != nil || b.textCall.pendingGFC != nil {
		return errors.New("City GFC text lacks its fresh constructor/owner slot")
	}
	var err error
	b.textCall.pendingGFC, err = gfc.AllocateGFCText(b.model.tree)
	if err != nil {
		return err
	}
	*slot, b.textCall.pendingGFC = b.textCall.pendingGFC, nil
	return &nap.UnsupportedCurrent{Operation: "city label text has negative scale"}
}

func (b *cityBillboardRuntime) moveBitmapText(text *gfc.FFontText, marker nap.CurrentAVReference) error {
	root, err := text.Root()
	if err != nil {
		return err
	}
	tree, object, err := marker.Resolve()
	if err != nil {
		return err
	}
	if tree != b.model.tree {
		return errors.New("City text marker moved outside its physical namespace")
	}
	local, err := tree.Local(object)
	if err != nil {
		return err
	}
	for axis, value := range local.Translation {
		if err = root.StoreMeshUpdateLocalTranslation(axis, value); err != nil {
			return err
		}
	}
	return nil
}

func storeBitmapTextScale(text *gfc.FFontText, value float32) error {
	root, err := text.Root()
	if err != nil {
		return err
	}
	return root.StoreMeshUpdateLocalScale(value)
}
