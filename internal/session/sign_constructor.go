//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

var _ signFontText = (*gfc.FFontText)(nil)

func (r *mapSignRecord) constructPhysical(raw []uint16) (err error) {
	if err = r.checkPhysical(); err != nil {
		return err
	}
	if r.physical.initialized {
		return errors.New("Sign constructor already entered")
	}
	defer func() {
		if err != nil {
			r.physical.failed(err)
		}
	}()
	h, p := r.query.host, r.query.provider
	display, err := r.formatSignCaption(raw, func(input []uint16) ([]uint16, error) {
		return ApplicationRawText(p, input)
	})
	if err != nil {
		return err
	}

	skip, err := r.query.skipGraphics()
	if err != nil || skip {
		return err
	}
	scale, err := signSizing(&h.engineSettings)
	if err != nil {
		return err
	}
	display, err = trimSignDisplayCaption(display, scale.fit, func(units []uint16, firstLine bool) (float32, error) {
		if err := r.query.check(); err != nil {
			return 0, err
		}
		font, err := h.borrowGameFont(p)
		if err != nil {
			return 0, err
		}
		return font.Measure(units, firstLine)
	})
	if err != nil {
		return err
	}
	tree, err := h.graphicsAssets.NewPlotTree()
	if err != nil {
		return err
	}
	if err = r.physical.model.initializeBillboard(tree); err != nil {
		return err
	}
	text := gfc.AllocateFFontText()
	r.physical.text = text
	font, err := h.borrowGameFont(p)
	if err != nil {
		return err
	}
	if err = text.Initialize(tree, font); err != nil {
		return err
	}
	if err = text.Assign(display, false); err != nil {
		return err
	}
	if err = text.SetCompanionColor([4]float32{}); err != nil {
		return err
	}
	fontRoot, err := text.Root()
	if err != nil {
		return err
	}
	calls, err := r.query.graphCalls()
	if err != nil {
		return err
	}
	if err = r.physical.model.assemble(fontRoot, calls, scale); err != nil {
		return err
	}
	if err = r.physical.model.bind(&r.physical.entityModelMetadata, nap.CurrentModelMetadataCall{
		Assets: h.graphicsAssets,
		Attach: h.currentAttachServices(p),
	}); err != nil {
		return err
	}

	return r.registerPhysical()
}
