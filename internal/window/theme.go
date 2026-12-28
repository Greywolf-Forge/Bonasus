//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/nap"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"reflect"
	"slices"
)

func (w *Window) themeImage(layer theme.PanelLayer) (cachedTexture, error) {
	key := "theme:" + layer.Namespace + "/" + layer.Path
	if t, ok := w.textures.byPath[key]; ok {
		return t, nil
	}
	img, src, data, e := w.readThemeImage(layer)
	if e != nil {
		return cachedTexture{}, e
	}
	return w.cacheCanvasTGA(key, img, src, data)
}

func (w *Window) cacheCanvasTGA(key string, img *image.NRGBA, src assets.Source, data []byte) (cachedTexture, error) {
	size := img.Bounds()
	ref, e := textureBytes(w, img.Pix, size.Dx(), size.Dy(), 5)
	if e != nil {
		return cachedTexture{}, e
	}
	t := cachedTexture{ref: ref, mipCount: 1, info: SceneTexture{Path: src.Path, Layer: src.Layer, Archive: src.Archive, SourceSHA256: fmt.Sprintf("%x", sha256.Sum256(data)), Width: uint32(size.Dx()), Height: uint32(size.Dy())}}
	w.textures.byPath[key] = t
	return t, nil
}

func (w *Window) readThemeImage(layer theme.PanelLayer) (*image.NRGBA, assets.Source, []byte, error) {
	if w.textures.catalog == nil {
		return nil, assets.Source{}, nil, errors.New("theme has no resource mount")
	}
	file, src, e := w.textures.catalog.OpenThemeResource(layer.Namespace, layer.Path)
	if e != nil {
		return nil, assets.Source{}, nil, e
	}
	return readCanvasTGA(file, src)
}

func readCanvasTGA(file io.ReadCloser, src assets.Source) (*image.NRGBA, assets.Source, []byte, error) {
	data, e := io.ReadAll(file)
	if e = errors.Join(e, file.Close()); e != nil {
		return nil, assets.Source{}, nil, e
	}

	img, e := nap.DecodeColorTGA(data, 256<<20)
	if e != nil {
		return nil, assets.Source{}, nil, fmt.Errorf("theme image %s: %w", src.Path, e)
	}
	return img, src, data, nil
}

const addThemeShader = "shader_type canvas_item;\nrender_mode unshaded, blend_add;\nvoid fragment(){COLOR.a=1.0;}"

type themeDraw struct {
	layer      theme.PanelLayer
	tex        cachedTexture
	region     [4]int
	dest       gfc.Rect
	borderOnly bool
	gridClamp  bool
	mode       theme.BitmapMode
}

type panelKey struct {
	screen uint64
	name   string
}
type panelPaint struct {
	wrapper, art  nodeRef
	style         theme.Style
	width, height int32
	generation    uint64
	hasColor      bool
	color         [3]int32
	textures      []SceneTexture
}

func (s *scene) panel(parent nodeRef, v gfc.ScreenWidget, report *SceneReport, titleHeight *int, screen uint64) (nodeRef, error) {
	if v.NamedStyle.Name == "" {
		return nil, fmt.Errorf("panel %q has no mounted theme style (factory %d)", v.Name, v.Style)
	}
	style := v.NamedStyle

	s.w.textures.warmTheme(style)
	if v.HasPanelRGB {
		v.NamedStyle = style.WithPanelColor(v.PanelRGB)
	}
	if v.Text != "" {
		return s.titledPanel(parent, v, report, titleHeight)
	}

	if titleHeight != nil {
		*titleHeight = 0
	}
	key := panelKey{screen, v.Name}
	retain := screen != 0 && v.Name != "" && s.tree != nil
	if retain && s.previous != nil && s.tree.frame.SameOwner(s.previous.frame) {
		old, ok := s.previous.panelPaint[key]
		if ok && old.style == style && old.hasColor == v.HasPanelRGB && old.color == v.PanelRGB && old.width == v.Rect.Width && old.height == v.Rect.Height && old.generation == s.w.textures.generation {
			wrapper := s.add(parent, "Control")
			s.set(wrapper, "set_mouse_filter", 2)
			s.tree.transfers = append(s.tree.transfers, subtreeTransfer{container: old.art, from: old.wrapper, to: wrapper})
			old.wrapper = wrapper
			s.tree.rememberPanel(key, old)
			report.Textures = append(report.Textures, old.textures...)
			return wrapper, s.err
		}
	}
	skin, e := v.NamedStyle.PassivePanel()
	if e != nil {

		return s.titledPanel(parent, v, report, titleHeight)
	}

	dx, dy := int(v.Rect.Width), int(v.Rect.Height)-skin.Top
	if dx <= 0 || dy <= 0 {
		return s.paintLayers(parent, nil, report)
	}
	plans, reason, e := s.planLayers(skin.Layers, dx, dy, skin.Top)
	if e != nil {
		return nil, e
	}
	if reason != "" {
		return nil, fmt.Errorf("panel %q (%s at %s/%s:%d): %s", v.Name, style.Name, style.Layer, style.File, style.Line, reason)
	}
	if !retain || len(plans) == 0 {
		return s.paintLayers(parent, plans, report)
	}
	wrapper := s.add(parent, "Control")
	s.set(wrapper, "set_mouse_filter", 2)
	start := len(report.Textures)
	art, err := s.paintLayers(wrapper, plans, report)
	if err != nil {
		return nil, err
	}
	s.tree.rememberPanel(key, panelPaint{wrapper: wrapper, art: art, style: style, hasColor: v.HasPanelRGB, color: v.PanelRGB,
		width: v.Rect.Width, height: v.Rect.Height, generation: s.w.textures.generation,
		textures: slices.Clone(report.Textures[start:])})
	return wrapper, s.err
}

func (t *DialogTree) rememberPanel(key panelKey, paint panelPaint) {
	if t.panelPaint == nil {
		t.panelPaint = make(map[panelKey]panelPaint)
	}
	t.panelPaint[key] = paint
}

type panelResize struct {
	key   panelKey
	node  nodeRef
	plans []themeDraw
}

func (s *scene) preparePanelResize(id uint64, node nodeRef, w gfc.ScreenWidget) (panelResize, bool, error) {
	change := panelResize{key: panelKey{id, w.Name}, node: node}
	style := w.NamedStyle
	if w.HasPanelRGB {
		style = style.WithPanelColor(w.PanelRGB)
	}
	skin, err := style.PassivePanel()
	if err != nil || w.Rect.Width <= 0 || int(w.Rect.Height) <= skin.Top {
		return change, false, nil
	}
	plans, reason, err := s.planLayers(skin.Layers, int(w.Rect.Width), int(w.Rect.Height)-skin.Top, skin.Top)
	if reason != "" || err != nil {
		return change, false, err
	}
	old, ok := s.tree.panelPaint[change.key]
	if !ok {
		return change, len(plans) == 0, nil
	}
	if old.wrapper != node || old.art == nil || old.generation != s.w.textures.generation || len(plans) == 0 {
		return change, false, nil
	}
	count := 0
	for _, p := range plans {
		if p.mode != theme.BitmapFill {
			if count >= len(old.textures) || !reflect.DeepEqual(old.textures[count], themeReceipt(p)) {
				return change, false, nil
			}
			count++
		}
	}
	change.plans = plans
	return change, count == len(old.textures), nil
}

func (r panelResize) apply(s *scene, rect gfc.Rect) error {
	if len(r.plans) != 0 {
		old := s.tree.panelPaint[r.key]
		art, err := s.paintLayers(r.node, r.plans, &SceneReport{})
		if err != nil {
			return err
		}
		if err := s.w.destroySceneNode(old.art); err != nil {
			return err
		}
		old.art, old.width, old.height = art, rect.Width, rect.Height
		s.tree.rememberPanel(r.key, old)
	}
	s.place(r.node, rect)
	return s.err
}

func (s *scene) planLayers(layers []theme.PanelLayer, dx, dy, top int) ([]themeDraw, string, error) {
	var plans []themeDraw
	for _, layer := range layers {
		if layer.Center == theme.BitmapFill {
			m, in := layer.Margin, layer.Indent
			x, y := in[0]+m[0], in[1]+m[1]
			width, height := dx-x-in[2]-m[2], dy-y-in[3]-m[3]
			if width > 0 && height > 0 {
				plans = append(plans, themeDraw{layer: layer, mode: theme.BitmapFill, dest: gfc.Rect{X: int32(x), Y: int32(top + y), Width: int32(width), Height: int32(height)}})
			}
			continue
		}
		t, e := s.w.themeImage(layer)
		if e != nil {
			return nil, "", e
		}
		tw, th := int(t.info.Width), int(t.info.Height)
		if tw%layer.Columns != 0 || th%layer.Rows != 0 {
			return nil, "", fmt.Errorf("%s does not contain the declared theme grid", layer.Path)
		}
		sw, sh := tw/layer.Columns, th/layer.Rows
		in, m := layer.Indent, layer.Margin
		x, y, w, h := in[0], top+in[1], dx-in[0]-in[2], dy-in[1]-in[3]

		if w <= 0 || h <= 0 {
			continue
		}

		gridClamp := needsGridClamp(layer)
		short := w < m[0]+m[2] || h < m[1]+m[3]

		unblendedEdges := (layer.Add || layer.Overwrite) && layer.Center == theme.BitmapEmpty && m != [4]int{} && layer.Sides != theme.BitmapEmpty
		splitSides := layer.Sides == theme.BitmapScale || layer.Sides == theme.BitmapBilinear
		sideFlags := layer.EmptyLeft || layer.EmptyRight || layer.VFixedCenterLeft || layer.VFixedCenterRight
		split := unblendedEdges || splitSides && (short || sideFlags || layer.Center == theme.BitmapFixed && m != [4]int{})
		if split && !layer.HiddenSides && sw >= m[0]+m[2] && sh >= m[1]+m[3] {
			xs := bitmapAxis(sw, w, m[0], m[2], layer.Clip)
			ys := bitmapAxis(sh, h, m[1], m[3], layer.Clip)
			flat := layer
			flat.Margin = [4]int{}

			middle := xs
			if layer.EmptyLeft || layer.EmptyRight {
				left, right := m[0], m[2]
				if layer.EmptyLeft {
					left = 0
				}
				if layer.EmptyRight {
					right = 0
				}
				offered := bitmapAxis(sw, w, left, right, layer.Clip)
				for i := range middle {
					middle[i].dst, middle[i].dstSize = offered[i].dst, offered[i].dstSize
				}
			}
			for yi, yy := range ys {
				columns := xs
				if yi == 1 {
					columns = middle
				}
				for xi, xx := range columns {

					yy := yy
					if yi == 1 && (xi == 0 && layer.VFixedCenterLeft || xi == 2 && layer.VFixedCenterRight) {
						yy = verticalFixedCenter(yy)
					}
					if xx.dstSize <= 0 || yy.dstSize <= 0 || xx.srcSize <= 0 || yy.srcSize <= 0 {
						continue
					}
					mode := layer.Sides
					if yi == 1 {
						switch xi {
						case 0:
							if layer.EmptyLeft {
								continue
							}
						case 2:
							if layer.EmptyRight {
								continue
							}
						case 1:
							mode = layer.Center
							if mode == theme.BitmapEmpty {
								continue
							}

						}
					}

					if xx.srcSize != xx.dstSize && xi != 1 || yy.srcSize != yy.dstSize && yi != 1 {
						if layer.Clip == theme.ClipBilinear {
							mode = theme.BitmapBilinear
						} else if layer.Clip == theme.ClipScale {
							mode = theme.BitmapScale
						}
					}
					dest := gfc.Rect{X: int32(x + xx.dst), Y: int32(y + yy.dst), Width: int32(xx.dstSize), Height: int32(yy.dstSize)}
					if mode == theme.BitmapFixed {
						dest = fixedBitmapRect(dest, xx.srcSize, yy.srcSize)
					}
					plans = append(plans, themeDraw{gridClamp: gridClamp, layer: flat, tex: t, region: [4]int{layer.Column*sw + xx.src, layer.Row*sh + yy.src, xx.srcSize, yy.srcSize}, dest: dest, mode: mode})
				}
			}
			continue
		}
		if sideFlags {
			return nil, "explicit side flags with unsupported sampler", nil
		}
		if short || sw < m[0]+m[2] || sh < m[1]+m[3] {
			return nil, "short-side bitmap operation", nil
		}
		region := [4]int{layer.Column * sw, layer.Row * sh, sw, sh}
		dest := gfc.Rect{X: int32(x), Y: int32(y), Width: int32(w), Height: int32(h)}
		visibleSides := m != [4]int{} && !layer.HiddenSides && layer.Sides != theme.BitmapEmpty
		if visibleSides && layer.Center == layer.Sides {
			plans = append(plans, themeDraw{gridClamp: gridClamp, layer: layer, tex: t, region: region, dest: dest, mode: layer.Center})
			continue
		}
		if visibleSides {
			plans = append(plans, themeDraw{layer: layer, tex: t, region: region, dest: dest, mode: layer.Sides, borderOnly: true})
		}
		cw, ch := sw-m[0]-m[2], sh-m[1]-m[3]
		w, h = w-m[0]-m[2], h-m[1]-m[3]
		if layer.Center == theme.BitmapEmpty || cw == 0 || ch == 0 || w == 0 || h == 0 {
			continue
		}
		x, y = x+m[0], y+m[1]
		layer.Margin = [4]int{}
		region = [4]int{region[0] + m[0], region[1] + m[1], cw, ch}
		dest = gfc.Rect{X: int32(x), Y: int32(y), Width: int32(w), Height: int32(h)}
		if layer.Center == theme.BitmapFixed {
			dest = fixedBitmapRect(dest, cw, ch)
		}
		plans = append(plans, themeDraw{gridClamp: gridClamp, layer: layer, tex: t, region: region, dest: dest, mode: layer.Center})
	}
	return plans, "", nil
}

func (s *scene) paintLayers(parent nodeRef, plans []themeDraw, report *SceneReport) (nodeRef, error) {
	node := s.add(parent, "Control")
	s.set(node, "set_mouse_filter", 2)
	for _, p := range plans {
		var leaf themePaintLeaf
		if err := leaf.apply(s, node, p); err != nil {
			return nil, err
		}
		if p.mode != theme.BitmapFill {
			report.Textures = append(report.Textures, themeReceipt(p))
		}
	}
	return node, s.err
}

func fixedBitmapRect(offered gfc.Rect, width, height int) gfc.Rect {
	w, h := int32(width), int32(height)
	return gfc.Rect{X: offered.X + offered.Width/2 - w/2, Y: offered.Y + offered.Height/2 - h/2, Width: w, Height: h}
}

func verticalFixedCenter(section bitmapSection) bitmapSection {
	offset := section.dstSize/2 - section.srcSize/2
	if offset < 0 {
		section.src -= offset
	} else {
		section.dst += offset
	}
	section.dstSize = min(section.dstSize, section.srcSize)
	section.srcSize = section.dstSize
	return section
}

type bitmapSection struct{ src, srcSize, dst, dstSize int }

func bitmapAxis(source, available, first, last int, clip theme.BitmapClip) [3]bitmapSection {
	near, far := first, last
	if deficit := first + last - available; deficit > 0 {
		near -= (deficit + 1) / 2
		far -= deficit / 2
	}
	nearSource, farSource := near, far
	if clip != theme.ClipCut {
		nearSource, farSource = first, last
	}
	return [3]bitmapSection{
		{0, nearSource, 0, near},
		{first, source - first - last, near, available - near - far},
		{source - farSource, farSource, available - far, far},
	}
}
