package window

import (
	"errors"
	"fmt"
	"image"
	"image/draw"

	"bonasusx5/internal/gfc/theme"
)

func validateToggleGlyph(size image.Point, layers []theme.PanelLayer) error {
	const pixelBudget = 256 << 20 / 4
	if size.X <= 0 || size.Y <= 0 || size.X > pixelBudget/size.Y {
		return errors.New("invalid toggle image extent")
	}
	for _, layer := range layers {
		if layer.Center != theme.BitmapFixed || layer.Margin != [4]int{} || layer.Add || layer.SignedRGB {
			return fmt.Errorf("%s requires non-fixed toggle section or blend", layer.Path)
		}
	}
	return nil
}

func renderToggleGlyph(size image.Point, layers []theme.PanelLayer, load func(theme.PanelLayer) (*image.NRGBA, error)) (*image.NRGBA, error) {
	if err := validateToggleGlyph(size, layers); err != nil {
		return nil, err
	}
	result := image.NewNRGBA(image.Rectangle{Max: size})
	for _, layer := range layers {
		atlas, e := load(layer)
		if e != nil {
			return nil, e
		}
		bounds := atlas.Bounds()
		if bounds.Dx()%layer.Columns != 0 || bounds.Dy()%layer.Rows != 0 {
			return nil, fmt.Errorf("%s has an invalid toggle atlas grid", layer.Path)
		}
		w, h := bounds.Dx()/layer.Columns, bounds.Dy()/layer.Rows
		from := bounds.Min.Add(image.Pt(layer.Column*w, layer.Row*h))
		in := layer.Indent
		left, top := in[0]+(size.X-in[0]-in[2])/2-w/2, in[1]+(size.Y-in[1]-in[3])/2-h/2
		dst := image.Rect(left, top, left+w, top+h).Intersect(result.Bounds())
		if dst.Empty() {
			continue
		}
		from = from.Add(dst.Min.Sub(image.Pt(left, top)))
		tint := image.NewNRGBA(image.Rectangle{Max: dst.Size()})
		for y := 0; y < dst.Dy(); y++ {
			a, b := atlas.PixOffset(from.X, from.Y+y), tint.PixOffset(0, y)
			for x := 0; x < dst.Dx()*4; x++ {
				tint.Pix[b+x] = byte((int(atlas.Pix[a+x])*int(layer.Modulate[x%4]) + 127) / 255)
			}
		}
		draw.Draw(result, dst, tint, image.Point{}, draw.Over)
	}
	return result, nil
}
