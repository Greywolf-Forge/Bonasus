//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type tableInks map[theme.TableTextRole]*tableInkGroup

type tableInkGroup struct {
	ref      gfc.ActivityRef
	style    theme.Style
	name     string
	role     theme.TableTextRole
	disabled bool
	ink      theme.TableCaptionInk
	pending  string
	labels   []tableInkLabel
}

func (inks tableInks) get(s *scene, v gfc.ScreenWidget, ref gfc.ActivityRef, role theme.TableTextRole) *tableInkGroup {
	if g := inks[role]; g != nil {
		return g
	}
	g := &tableInkGroup{ref: ref, style: v.NamedStyle, name: v.Name, role: role, disabled: v.Disabled}
	inks[role] = g
	if err := g.resolve(theme.TableActivityUnknown); err != nil {
		if s.err == nil {
			s.err = err
		}
	} else if g.pending != "" {
		s.tree.tableInks = append(s.tree.tableInks, g)
	}
	return g
}

func (g *tableInkGroup) resolve(activity theme.TableActivity) error {
	ink, p, err := g.style.TableCaptionInk(g.role, activity, g.disabled)
	if err != nil {
		return fmt.Errorf("%s caption: %w", g.name, err)
	}
	if p != "" {
		p = g.name + ": " + p
	}
	g.ink, g.pending = ink, p
	return nil
}

type tableInkLabel struct {
	node  nodeRef
	text  string
	align int32
}

func (g *tableInkGroup) format(s *scene, v tableInkLabel) string {
	format := caption.FormatStyled
	if g.ink.TextSourceAlpha {
		format = caption.FormatSourceAlpha
	}
	return s.setFormattedCaption(v.node, v.text, v.align, s.faceSpan(g.style), format)
}

func (g *tableInkGroup) bind(s *scene, label nodeRef, text string, align int32) string {
	v := tableInkLabel{label, text, align}
	plain := g.format(s, v)
	if g.pending != "" {
		g.labels = append(g.labels, v)
		s.set(label, "set_self_modulate", rgba{})
	} else {
		s.paintTableInk(label, g.ink)
	}
	return plain
}

func (s *scene) paintTableInk(label nodeRef, ink theme.TableCaptionInk) {
	s.titleColors(label, theme.PanelTitleCaption{Foreground: ink.Text, Shadow: ink.Shadow, ShadowDraw: ink.ShadowDraw})
	if !ink.ShadowDraw {
		s.set(label, "add_theme_color_override", "font_shadow_color", rgba{})
	}
}
