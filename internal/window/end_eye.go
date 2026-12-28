//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
	"time"
)

type eyeClock struct{ phase float32 }

func (c *eyeClock) tick(dt time.Duration) bool {
	x := float64(c.phase) + float64(float32(min(max(dt, 0), 250*time.Millisecond).Seconds()))
	if x >= 1.5 {
		c.phase = float32(x - 1.5)
		return true
	}
	c.phase = float32(x)
	return false
}

func (c eyeClock) pulse() float32 {
	if c.phase <= .5 {
		return c.phase
	}
	if c.phase < 1 {
		return .5 - (c.phase - .5)
	}
	return 0
}

func (s *scene) mountEndMessage(label nodeRef, style theme.Style) error {
	s.set(label, "set_autowrap_mode", 0)
	if style.Name != "" {
		face, err := style.NumericFont(2, "")
		if err != nil {
			return err
		}
		font, err := s.w.titleFont(face)
		if err != nil {
			return err
		}
		front, err := style.Color("GFC_Control_Color_Text_Default")
		if err != nil {
			return err
		}
		back, err := style.Color("GFC_Control_Color_TextShadow_Default")
		if err != nil {
			return err
		}

		front[3], back[3] = 255, 255
		s.styleTitleLabel(label, &font.face)
		s.set(label, "set_fit_content", false)
		s.titleColors(label, theme.PanelTitleCaption{Foreground: front, Shadow: back, ShadowDraw: true})
	}
	s.tree.endMessages = append(s.tree.endMessages, label)
	s.paintEndMessage(label)
	return s.err
}

func (c eyeClock) messageAlpha() uint8 {
	return 255 - uint8(255*float64(c.pulse())/.5)
}

func (s *scene) paintEndMessage(label nodeRef) {
	alpha := s.w.eyeClock.messageAlpha()
	s.set(label, "set_self_modulate", rgba{1, 1, 1, float32(alpha) / 255})
}

type eyeState struct {
	current, target string
	hiddenRevision  uint64
	red             [4]uint8
	hasRed          bool
}

func (e *eyeState) accept(v gfc.ScreenWidget) {
	if e.current == "" {
		e.current = "Gray"
	}
	if v.HiddenEndRevision > e.hiddenRevision {
		e.current = v.HiddenEndState
		e.hiddenRevision = v.HiddenEndRevision
	}
	e.target = v.EndState
}
func (e *eyeState) color(c eyeClock, wrapped bool, palette map[string][4]uint8) ([4]uint8, bool) {
	if wrapped {
		e.current = e.target
	}
	from, to := palette[e.current], palette[e.target]
	settled := e.current == "Red" && e.target == "Red"
	phase := c.phase * float32(1.0/3.0)
	if settled {
		to = palette["DarkRed"]
		phase = c.pulse()
	} else if e.current == "Red" {
		if !e.hasRed {
			return [4]uint8{}, false
		}
		from = e.red
	}
	out := from
	if from != to {
		q := int(255 * float64(phase) / .5)
		for i := range out {
			out[i] = uint8(((int(from[i]) + 1) * (255 - q) >> 8) + ((int(to[i]) + 1) * q >> 8))
		}
	}
	if settled {
		e.red = out
		e.hasRed = true
	}
	return out, true
}

type controlKey struct{ screen, allocation uint64 }
type endEye struct {
	key     controlKey
	node    nodeRef
	state   eyeState
	palette map[string][4]uint8
	last    [4]uint8
	painted bool
}

func (t *DialogTree) acceptEndTurnState(id uint64, v gfc.ScreenWidget) {
	for i := range t.eyes {
		eye := &t.eyes[i]
		if eye.key == (controlKey{id, v.Allocation()}) {
			eye.state.accept(v)
			return
		}
	}
}

func (e *endEye) draw(s *scene, c eyeClock, wrapped bool) {
	if s.integer(e.node, "is_visible_in_tree") == 0 {
		return
	}
	value, ok := e.state.color(c, wrapped, e.palette)
	if !ok {
		s.set(e.node, "set_modulate", rgba{})
		e.painted = false
		return
	}
	if e.painted && e.last == value {
		return
	}
	s.set(e.node, "set_modulate", rgba{float32(value[0]) / 255, float32(value[1]) / 255, float32(value[2]) / 255, float32(value[3]) / 255})
	e.last, e.painted = value, true
}

func (s *scene) drawEndEye(node nodeRef, screen uint64, v gfc.ScreenWidget, report *SceneReport) error {
	pending := func(reason string) error {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s: %s", v.Name, reason))
		return nil
	}
	skin, err := v.NamedStyle.BitmapLayers("SF_CtrlTheme_Civ4_Control_Button_EndTurn_Skin")
	if err != nil {
		return pending(err.Error())
	}
	if len(skin) == 0 {
		return nil
	}
	colors := map[string][4]uint8{}
	for _, name := range []string{"Green", "Red", "DarkRed", "Gray"} {
		prop := name
		if name == "Gray" {
			prop = "Disable"
		}
		color, err := v.NamedStyle.Color("SF_CtrlTheme_Civ4_Control_Color_EndTurnDot_" + prop)
		if err != nil {
			return pending(err.Error())
		}
		colors[name] = color
	}

	plan, why, err := s.planLayers(skin, int(v.Rect.Width), int(v.Rect.Height), 0)
	if err != nil {
		return err
	}
	if why != "" {
		return pending(why)
	}
	for i := range plan {
		plan[i].dest.Y--
	}
	if !plan[0].layer.SignedRGB {
		return pending("end-turn eye uses a different factor operation")
	}
	plan[0].layer.Modulate = [4]uint8{255, 255, 255, 255}
	paint, err := s.paintLayers(node, plan[:1], report)
	if err != nil {
		return err
	}
	if len(plan) > 1 {
		if _, err := s.paintLayers(node, plan[1:], report); err != nil {
			return err
		}
	}
	key := controlKey{screen, v.Allocation()}
	eye := endEye{key: key, node: paint, palette: colors}
	if old := s.w.gui; old != nil && old.frame.SameOwner(s.tree.frame) {
		for i := range old.eyes {
			if old.eyes[i].key == key {
				eye.state = old.eyes[i].state
				break
			}
		}
	}
	eye.state.accept(v)
	c, ok := eye.state.color(s.w.eyeClock, false, colors)
	if ok {
		s.set(paint, "set_modulate", rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, float32(c[3]) / 255})
		eye.last, eye.painted = c, true
	} else {
		s.set(paint, "set_modulate", rgba{})
	}
	s.tree.eyes = append(s.tree.eyes, eye)
	return s.err
}
