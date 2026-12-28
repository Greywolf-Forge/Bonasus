//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "hud.h"
*/
import "C"

import (
	"errors"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type hudMarker struct {
	indicator presentation.PlotIndicator
	start     uint32
	duration  int64
}

type hudMarkers struct {
	live           []hudMarker
	art            presentation.PlotIndicators
	base, combined *presentation.PlotIndicators
}

func (m HUDMessage) markerVisibility() presentation.IndicatorVisibility {
	switch {
	case m.Offscreen && m.Onscreen:
		return presentation.IndicatorAlways
	case m.Offscreen:
		return presentation.IndicatorOffScreen
	case m.Onscreen:
		return presentation.IndicatorOnScreen
	default:
		return presentation.IndicatorNever
	}
}

func noticeArtTag(kind int) string {
	switch kind {
	case 0:
		return "INTERFACE_ICON_INFO"
	case 1:
		return "INTERFACE_ICON_ACTION"
	case 2:
		return "INTERFACE_ICON_COMBAT"
	case 3:
		return "INTERFACE_ICON_WARNING"
	}
	return "INTERFACE_GENERAL_QUESTIONMARK"
}

func (v *hudMarkers) show(p gamecore.Provider, h *services, m HUDMessage, color [4]float32) error {
	var point C.x5_hud_target_point
	var f C.x5_failure
	if C.x5_hud_plot_v1(p.Handle, p.Base, C.int(m.X), C.int(m.Y), &point, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil || point.valid == 0 {
		return err
	}
	if h.mainMinimapReceiver != nil {
		if _, surface := h.mainMinimapReceiver(); surface != nil {
			if err := surface.FlashPlot(m.X, m.Y, color, float32(point.duration)); err != nil {
				return err
			}
		}
	}
	mode := m.markerVisibility()
	if mode == presentation.IndicatorNever || point.duration == 0 {
		return nil
	}
	if v.art.Name == "" {
		art := presentation.PlotIndicators{Name: "GENERAL", PlotSize: float32(point.plotSize)}
		if err := readIndicatorArt(p, &art); err != nil {
			return err
		}
		v.art = art
	}
	icon := m.Icon
	if icon == "" {
		var err error
		icon, err = InterfaceGraphic(p, noticeArtTag(m.Type))
		if err != nil {
			return err
		}
	}
	item := presentation.PlotIndicator{
		Point:      [2]float32{float32(point.x), float32(point.y)},
		Color:      [3]float32{color[0], color[1], color[2]},
		Visibility: mode, Icon: icon, Help: m.Text,
	}
	v.add(item, GameMilliseconds(), int(point.duration))
	return nil
}

func (v *hudMarkers) add(item presentation.PlotIndicator, now uint32, seconds int) {
	v.live = append(v.live, hudMarker{item, now, 1000 * int64(seconds)})
	v.combined = nil
}

func (l *HUDLines) WithIndicators(base *presentation.PlotIndicators) *presentation.PlotIndicators {
	if len(l.markers.live) == 0 {
		return base
	}
	return l.markers.view(base, GameMilliseconds())
}

func (v *hudMarkers) view(base *presentation.PlotIndicators, now uint32) *presentation.PlotIndicators {
	n := len(v.live)
	v.live = slices.DeleteFunc(v.live, func(item hudMarker) bool {
		return item.duration >= 0 && int64(now-item.start) >= item.duration
	})
	if len(v.live) == 0 {
		v.base, v.combined = nil, nil
		return base
	}
	if v.combined != nil && v.base == base && n == len(v.live) {
		return v.combined
	}
	dst := v.art
	if base != nil {
		dst = *base

		if dst.Arrow == "" {
			dst.Arrow, dst.Overlay, dst.Mask = v.art.Arrow, v.art.Overlay, v.art.Mask
		}
		if dst.PlotSize == 0 {
			dst.PlotSize = v.art.PlotSize
		}
	}
	items := make([]presentation.PlotIndicator, len(dst.Items), len(dst.Items)+len(v.live))
	copy(items, dst.Items)
	for _, m := range v.live {
		items = append(items, m.indicator)
	}
	dst.Items = items
	v.base, v.combined = base, &dst
	return &dst
}
