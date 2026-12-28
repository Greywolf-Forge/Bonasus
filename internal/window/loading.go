//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/cvrandom"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
	"runtime/cgo"
	"strings"
	"time"
	"unsafe"
)

type LoadingBackground struct {
	window  *Window
	root    nodeRef
	artwork nodeRef
	show    *loadingShowControls
}

func (b *LoadingBackground) Set(w *Window, path string) error {
	if err := b.Close(); err != nil || path == "" {
		return err
	}
	if err := w.check(); err != nil {
		return err
	}
	var parent unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	s := scene{w: w}

	b.root = s.add(nodeRef(parent), "CanvasLayer")
	b.window = w
	s.set(b.root, "set_layer", 1)

	clear := s.add(b.root, "ColorRect")
	s.set(clear, "set_color", rgba{0, 0, 0, 1})
	s.set(clear, "set_mouse_filter", 2)
	s.set(clear, "set_anchors_and_offsets_preset", 15)
	texture := s.add(b.root, "TextureRect")
	b.artwork = texture
	s.set(texture, "set_mouse_filter", 0)
	s.set(texture, "set_texture_filter", 2)
	s.set(texture, "set_expand_mode", 1)
	s.set(texture, "set_stretch_mode", 0)
	s.set(texture, "set_anchors_and_offsets_preset", 15)
	if _, err := s.attachTexture(texture, path); err != nil {
		return errors.Join(err, b.Close())
	}
	return s.err
}

func (b *LoadingBackground) Close() error {
	if err := b.CloseShow(); err != nil {
		return err
	}
	if b.root != nil {
		if err := b.window.check(); err != nil {
			return err
		}
		C.x5_scene_destroy(b.window.native, unsafe.Pointer(b.root))
	}
	*b = LoadingBackground{}
	return nil
}

type LoadingShow struct {
	Surface          *theme.WindowSurface
	End              bool
	Font             theme.FontFace
	Label            theme.PanelTitleCaption
	Banner           theme.Style
	Button, Progress theme.Style
	Slides           presentation.OrderedSlides
	Hints            []string
	Captions         [presentation.LoadFinishing + 1]string
	Stage            func() presentation.LoadingPhase
	Clock            func() uint32
	Play             string
}
type loadingShowControls struct {
	tree DialogTree

	source                                  LoadingShow
	root, node, old, current, label, button nodeRef
	progress                                horizontalProgress
	surface, banner                         *formSurface
	icons                                   [2]nodeRef
	hints                                   [5]nodeRef
	previous                                time.Time
	nextHint                                time.Time

	finishing      bool
	acceptedBy     string
	observedButton [4]float32
	observedFrame  [4]float32
	observedDraw   uint64
	phase          presentation.LoadingPhase
}

func (v *LoadingShow) BindHeading(registry *theme.Registry) error {
	label, err := registry.Lookup("GFC_Control_StandardLabel_Style")
	if err != nil {
		return err
	}
	if label == nil {
		return errors.New("loading requires the standard GFC label")
	}
	caption, err := label.TitleCaption("Default")
	if err != nil {
		return err
	}
	panel, err := registry.Lookup("Panel_Icon2_Style")
	if err != nil {
		return err
	}
	if panel == nil {
		return errors.New("loading requires Panel_Icon2_Style")
	}
	v.Label, v.Banner = caption, *panel
	return nil
}

func (v *loadingShowControls) mountHeading(s *scene, box nodeRef) error {
	style := v.source.Banner
	skin, err := style.Panel("Default")
	if err != nil {
		return err
	}
	spacing, err := style.BoxSpacing(true)
	if err != nil {
		return err
	}
	if spacing < 0 {
		return fmt.Errorf("invalid loading heading spacing %d", spacing)
	}
	stack := s.add(box, "MarginContainer")
	strip := s.add(stack, "Control")
	s.set(strip, "set_v_size_flags", 4)
	s.set(strip, "set_custom_minimum_size", vec2{0, 64})
	s.set(strip, "set_mouse_filter", 2)
	v.banner = &formSurface{frame: strip, skin: &theme.WindowSurface{Layers: skin.Layers}, name: style.Name, dirty: true}
	s.trackSurface(v.banner)
	row := s.add(stack, "HBoxContainer")
	s.set(row, "add_theme_constant_override", "separation", spacing)
	icon := func(i int, path string) error {
		n := s.add(row, "TextureRect")
		v.icons[i] = n
		s.set(n, "set_mouse_filter", 2)
		s.set(n, "set_v_size_flags", 4)
		_, err := s.attachTexture(n, path)
		return err
	}
	if err := icon(0, "Resource/Temp/popup_disk.tga"); err != nil {
		return err
	}
	v.label = s.add(row, "Label")
	s.set(v.label, "set_h_size_flags", 3)
	s.set(v.label, "set_horizontal_alignment", 1)
	s.set(v.label, "set_vertical_alignment", 1)
	s.set(v.label, "set_text", v.source.Captions[presentation.LoadOpen])
	if err := s.fileFont(v.label, v.source.Label.Face); err != nil {
		return err
	}
	s.styledLabelColors(v.label, v.source.Label)
	if err := icon(1, "Resource/Temp/popup_civ4.tga"); err != nil {
		return err
	}
	return s.err
}

func (b *LoadingBackground) OpenShow(source LoadingShow) (err error) {
	if b.window == nil || b.show != nil {
		return errors.New("ordered Loading child requires its live background")
	}
	if source.Surface == nil || source.Banner.Name == "" || source.Label.Face.Family == "" {
		return errors.New("loading requires mounted Window, Panel and Label styles")
	}
	if source.Stage == nil || source.Clock == nil || len(source.Hints) == 0 {
		return errors.New("Loading requires the active progress source and hints")
	}
	b.window.textures.warmTheme(source.Banner)
	v := &loadingShowControls{source: source, previous: time.Now()}
	b.show = v
	defer func() {
		if err != nil {
			err = errors.Join(err, b.CloseShow())
		}
	}()
	s := scene{w: b.window}
	v.root = s.add(b.root, "CenterContainer")
	v.tree.root, v.tree.window = v.root, b.window
	s.tree = &v.tree
	s.set(v.root, "set_anchors_and_offsets_preset", 15)
	s.set(v.root, "set_mouse_filter", 0)

	frame := s.add(v.root, "MarginContainer")
	for i, side := range []string{"left", "top", "right", "bottom"} {
		s.set(frame, "add_theme_constant_override", "margin_"+side, source.Surface.Border[i])
	}

	art := s.add(frame, "Node2D")
	v.surface = &formSurface{frame: frame, paintParent: art, skin: source.Surface, name: "Loading", dirty: true}
	s.trackSurface(v.surface)
	box := s.add(frame, "VBoxContainer")
	s.set(box, "add_theme_constant_override", "separation", 0)
	if source.Slides.Rows != nil {

		v.node = s.add(box, "TextureButton")
		s.set(v.node, "set_focus_mode", 0)
		s.set(v.node, "set_action_mode", 0)
		s.set(v.node, "set_custom_minimum_size", vec2{720, 480})
		hit := cgo.NewHandle(func(string) {
			if b.show == v {
				v.source.End = true
				if v.finishing {
					v.acceptedBy = "slide"
				}
			}
		})
		v.tree.textSignals = append(v.tree.textSignals, hit)
		s.listenText(v.node, "pressed", false, hit)
		for _, slot := range []*nodeRef{&v.old, &v.current} {
			*slot = s.add(v.node, "TextureRect")
			s.set(*slot, "set_mouse_filter", 2)
			s.set(*slot, "set_texture_filter", 2)
			s.set(*slot, "set_expand_mode", 1)
			s.set(*slot, "set_anchors_and_offsets_preset", 15)
		}
	}
	if err := v.mountHeading(&s, box); err != nil {
		return err
	}
	if err := v.progress.mount(&s, box, source.Progress); err != nil {
		return err
	}
	font, err := b.window.titleFont(source.Label.Face)
	if err != nil {
		return err
	}
	x, err := b.window.staticEditInkX(font)
	if err != nil {
		return err
	}
	width := float32(x) * 50
	for i := range v.hints {
		hint := s.add(box, "Label")
		v.hints[i] = hint
		s.set(hint, "hide")
		s.set(hint, "set_autowrap_mode", 3)
		s.set(hint, "set_horizontal_alignment", 1)
		s.set(hint, "set_custom_minimum_size", vec2{width, 0})
		s.styledLabelColors(hint, source.Label)
		if err := s.fileFont(hint, source.Label.Face); err != nil {
			return err
		}
	}
	if v.node == nil {
		return s.err
	}
	v.button = s.add(box, "Button")
	s.set(v.button, "set_text", source.Play)
	s.set(v.button, "set_h_size_flags", 4)
	s.set(v.button, "set_v_size_flags", 4)
	if err := s.fileFont(v.button, source.Font); err != nil {
		return err
	}
	if err := s.flowButton(v.button, v.button, source.Button, "Loading", nil); err != nil {
		return err
	}
	s.set(v.button, "hide")
	handler := cgo.NewHandle(func(string) {
		if b.show == v && v.finishing {
			v.acceptedBy = "button"
		}
	})
	v.tree.textSignals = append(v.tree.textSignals, handler)
	s.listenText(v.button, "pressed", false, handler)
	return s.err
}
func (b *LoadingBackground) WaitForPlay() bool {
	return b.show != nil && b.show.node != nil && !b.show.source.End
}
func (b *LoadingBackground) Advance(now time.Time, world bool) error {
	v := b.show
	if v == nil {
		return nil
	}
	s := scene{w: b.window}
	if !v.finishing {
		stage := v.source.Stage()
		if world {
			stage = presentation.LoadInterface
		}
		if stage != v.phase {
			v.phase = stage
			s.set(v.label, "set_text", v.source.Captions[stage])
		}
	}
	for _, surface := range []*formSurface{v.surface, v.banner} {
		if err := surface.refresh(&s); err != nil {
			return err
		}
		if len(surface.report.PendingGraphics) > 0 {
			return fmt.Errorf("%s: %v", surface.name, surface.report.PendingGraphics)
		}
	}
	if err := v.progress.paint(&s, uint32(v.phase), uint32(presentation.LoadFinishing)); err != nil {
		return err
	}
	if !now.Before(v.nextHint) {
		rng := cvrandom.Random(v.source.Clock())
		hint := v.source.Hints[rng.Draw(uint16(len(v.source.Hints)))]
		lines := strings.Split(hint, "\n")
		if len(lines) > len(v.hints) {
			return errors.New("Loading Hint exceeds its five source labels")
		}

		for i := range v.hints {
			var line string
			if i < len(lines) {
				line = lines[i]
			}
			s.set(v.hints[i], "set_text", line)
			s.set(v.hints[i], "set_visible", line != "")
		}
		v.nextHint = now.Add(30 * time.Second)
	}
	if v.node == nil {
		return s.err
	}
	if v.finishing {
		s.tree = &v.tree
		win := s.borrowedNode(v.button, "get_window")
		if err := v.tree.paintControls(&s, s.integer(win, "has_focus") != 0); err != nil {
			return err
		}
	}
	elapsed := now.Sub(v.previous)
	v.previous = now
	frame := v.source.Slides.Advance(float32(elapsed.Seconds()))
	if frame.Bind {

		v.old, v.current = v.current, v.old
		s.set(v.node, "move_child", v.current, 1)
		row := v.source.Slides.Rows[v.source.Slides.Next-1]
		if _, err := s.attachTexture(v.current, row.Path); err != nil {
			return err
		}
	}
	s.set(v.old, "set_modulate", rgba{frame.OldBrightness, frame.OldBrightness, frame.OldBrightness, frame.OldAlpha})
	s.set(v.current, "set_modulate", rgba{frame.Brightness, frame.Brightness, frame.Brightness, frame.Alpha})
	return s.err
}
func (b *LoadingBackground) Finish() error {
	v := b.show
	s := scene{w: b.window}
	v.finishing = true
	if b.artwork != nil {
		b.window.destroySceneNode(b.artwork)
		b.artwork = nil
	}
	s.set(v.label, "set_text", v.source.Captions[presentation.LoadFinishing])
	v.phase = presentation.LoadFinishing
	s.set(v.button, "show")
	s.set(v.button, "grab_focus")
	return s.err
}
func (b *LoadingBackground) PlayBounds() ([4]float32, error) {
	s := scene{w: b.window}
	v := b.show
	frame := s.observedRect(v.surface.frame)
	bounds := s.observedRect(v.button)
	if s.err != nil {
		return [4]float32{}, s.err
	}
	if bounds[2] <= 0 || bounds[3] <= 0 || v.surface.dirty || int(frame[2]) != v.surface.size[0] || int(frame[3]) != v.surface.size[1] {
		return [4]float32{}, nil
	}
	draw, err := b.window.DrawProgress()
	if err != nil {
		return [4]float32{}, err
	}

	if v.observedDraw == 0 || v.observedFrame != frame || v.observedButton != bounds {
		v.observedDraw = draw.Begun + 1
		v.observedFrame, v.observedButton = frame, bounds
	}
	if draw.Completed < v.observedDraw {
		return [4]float32{}, nil
	}
	return bounds, nil
}
func (b *LoadingBackground) AcceptedBy() string {
	if b.show != nil {
		return b.show.acceptedBy
	}
	return ""
}
func (b *LoadingBackground) CloseShow() error {
	v := b.show
	if v == nil {
		return nil
	}
	if e := b.window.check(); e != nil {
		return e
	}
	b.show = nil
	return v.tree.Close()
}
