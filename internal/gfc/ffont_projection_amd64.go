// SPDX-License-Identifier: MIT
package gfc

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"

	"bonasusx5/internal/nap"
)

type FFontAtlas struct {
	Key   string
	Image *image.NRGBA
}

type FFontQuad struct {
	Positions, UV [4]nap.NIFVec2
	Color         nap.NIFVec4
}

func (p ffontBitmapPlane) projectedAtlas() (*FFontAtlas, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	if p.physical == nil {
		return nil, errors.New("FFont projection has no processed pixel owner")
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(p.width), int(p.height)))
	if err := p.physical.ReadPhysicalBytes(p.offset, img.Pix); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("ffont:%dx%d:%x", p.width, p.height, sha256.Sum256(img.Pix))
	return &FFontAtlas{Key: key, Image: img}, nil
}

func (f *FFont) ProjectedAtlas() (*FFontAtlas, error) {
	if err := f.requireReady(); err != nil {
		return nil, err
	}
	if f.atlas == nil || f.atlas.Image == nil {
		return nil, errors.New("FFont has no published atlas")
	}
	return f.atlas, nil
}

func (t *FFontText) BillboardQuads() ([]FFontQuad, error) {
	if t == nil || t.closed || t.close != nil || t.assign != nil || t.colorCall != nil ||
		t.text == nil || !t.text.returned || t.text.destroyed {
		return nil, errors.New("FFont billboard requires completed text")
	}
	g := t.text
	tree, id, err := g.shape.Borrow().Resolve()
	if err != nil {
		return nil, err
	}
	local, err := tree.Local(id)
	if err != nil {
		return nil, err
	}
	out := make([]FFontQuad, g.cursor)
	for i := range out {
		out[i].Color = g.colors[i*4]
		for j := range out[i].Positions {
			k := 4*i + j
			p := g.positions[k]
			out[i].Positions[j] = nap.NIFVec2{X: p.X + local.Translation[0], Y: p.Z + local.Translation[1]}
			out[i].UV[j] = g.uv[k]
		}
	}
	return out, nil
}
