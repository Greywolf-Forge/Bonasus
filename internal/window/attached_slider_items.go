//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type attachedSliderItemContent struct {
	Definition  gfc.SliderItem
	Tick, Minor bool
	Text        string
}
type attachedSliderItemArt struct {
	location int32
	rect     gfc.Rect
	tick     bool
	skin     sliderSkin
	caption  sourceButtonCaption
}
type attachedSliderItems struct {
	profile     theme.SliderItemPaint
	content     []attachedSliderItemContent
	definitions []gfc.SliderItem
	captions    []sourceCaptionText
	font        *titleFont
	layout      gfc.SliderItemLayout
	root        nodeRef
	art         []attachedSliderItemArt
}

func (v *attachedSliderSkin) mountItems(s *scene, content []attachedSliderItemContent) error {
	if v.initialized || v.fixed || v.control.vertical || len(content) == 0 {
		return fmt.Errorf("slider items require a new horizontal nonfixed source attachment")
	}
	profile, err := v.profile.Style.SliderItemPaint(false)
	if err != nil {
		return err
	}
	items := &attachedSliderItems{profile: profile, content: append([]attachedSliderItemContent(nil), content...)}
	items.font, err = s.w.titleFont(profile.Metrics.Font)
	if err != nil {
		return err
	}
	items.definitions = make([]gfc.SliderItem, len(content))
	items.captions = make([]sourceCaptionText, len(content))
	margin := func(raw [4]int) [4]int32 {
		return [4]int32{int32(raw[0]), int32(raw[1]), int32(raw[2]), int32(raw[3])}
	}
	for i, item := range content {
		def := item.Definition
		if item.Tick {
			size := profile.Metrics.Tick
			if item.Minor {

				size[1] = profile.Metrics.MinorTick[1]
			}
			def.Size = [2]int32{int32(size[0]), int32(size[1])}
			def.Margin = margin(profile.Metrics.TickMargin)
		} else {
			if err := s.w.validateOrdinaryButtonCaption(profile.Style, item.Text); err != nil {
				return err
			}
			var prepared sourceCaptionText
			for mode := range prepared.passes {
				prepared.passes[mode] = profile.TextPasses(mode != 0)
				format := caption.FormatStyled
				if prepared.passes[mode].TextSourceAlpha {
					format = caption.FormatSourceAlpha
				}
				prepared.foreground[mode], prepared.plain = format(item.Text, 1, false, nil, s.faceSpan(profile.Style))
			}
			prepared.shadow, _ = caption.FormatForcedColor(item.Text, 1, false, nil, s.faceSpan(profile.Style))
			items.captions[i] = prepared

			var width, height int
			err := s.withFontProbe(items.font, true, func(probe fontProbe) error {
				probe.set(s, "set_use_bbcode", true)
				probe.set(s, "set_autowrap_mode", 0)
				probe.set(s, "set_horizontal_alignment", 0)
				probe.set(s, "set_text", prepared.foreground[0])
				width = s.integer(probe.node(s), "get_content_width")
				height = max(s.integer(probe.node(s), "get_content_height"), int(items.font.metrics.Height()))
				return s.err
			})
			if err != nil {
				return err
			}
			if width <= 0 || height <= 0 || width > math.MaxInt32 || height > math.MaxInt32 {
				return fmt.Errorf("slider Text item requires positive measured native dimensions")
			}
			def.Size = [2]int32{int32(width), int32(height)}
			def.Margin = margin(profile.Metrics.TextMargin)
		}
		items.definitions[i] = def
	}
	if _, err := v.model.PreferredItemBox(items.definitions, profile.Metrics); err != nil {
		return err
	}
	v.items = items

	minimum := v.model.MinimumBox()
	s.set(v.control.allocation, "set_custom_minimum_size", vec2{float32(minimum[0]), float32(minimum[1])})
	return s.err
}

func (v *attachedSliderSkin) preferredBox() (gfc.Rect, error) {
	if v.items != nil {
		return v.model.PreferredItemBox(v.items.definitions, v.items.profile.Metrics)
	}
	return v.model.PreferredBox()
}

func (v *attachedSliderSkin) rebuildItemPaint(s *scene) error {
	if v.items == nil {
		return nil
	}
	items := v.items
	items.root = s.add(v.root, "Control")
	items.art = nil
	s.set(items.root, "set_mouse_filter", 2)

	s.set(v.root, "move_child", items.root, 1)
	for _, placed := range items.layout.Items {
		content := items.content[placed.Item]
		art := attachedSliderItemArt{location: placed.Location, rect: placed.Rect, tick: content.Tick}
		if content.Tick {
			art.skin = s.sliderSkinLayers(items.root, placed.Rect, "slider.Tick.", items.profile.TickStates(),
				func(state string) ([]theme.PanelLayer, error) { return items.profile.TickLayers(state), nil }, &v.report)
		} else {
			art.caption.install(s, items.root, items.font, items.captions[placed.Item])
			r := placed.Rect
			art.caption.place(s, image.Rect(int(r.X), int(r.Y), int(r.X+r.Width), int(r.Y+r.Height)))
		}
		items.art = append(items.art, art)
	}
	if len(v.report.PendingGraphics) != 0 {
		return fmt.Errorf("source Slider item paint: %v", v.report.PendingGraphics)
	}
	return s.err
}

func (v *attachedSliderSkin) paintItems(s *scene, disabled, windowOff bool) error {
	if v.items == nil {
		return nil
	}
	point := s.vector2(v.root, "get_local_mouse_position")
	if s.err != nil {
		return s.err
	}
	x, y := int64(point.X), int64(point.Y)
	items := v.items
	for i := range items.art {
		art := &items.art[i]
		if art.tick {
			r := art.rect
			over := x >= int64(r.X) && x < int64(r.X)+int64(r.Width) &&
				y >= int64(r.Y) && y < int64(r.Y)+int64(r.Height)
			art.skin.show(s, items.profile.TickState(disabled, over, art.location == v.value, windowOff))
		} else {
			if err := art.caption.paint(s, items.profile.TextColors(disabled, windowOff), disabled); err != nil {
				return err
			}
		}
	}
	return s.err
}
