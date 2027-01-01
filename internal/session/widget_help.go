//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "widget_help.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"errors"
	"fmt"
	"unsafe"
)

var worldBuilderHelpKeys = [...]string{
	"TXT_KEY_ACTION_SAVE",
	"TXT_KEY_ACTION_LOAD",
	"TXT_KEY_WB_CHANGE_ALL_PLOTS",
	"TXT_KEY_WB_LANDMARK_PLOTS",
	"TXT_KEY_WB_ERASE_PLOTS",
	"TXT_KEY_WB_EXIT",
	"TXT_KEY_WB_EDIT_UNIT",
	"TXT_KEY_WB_EDIT_CITY",
	"TXT_KEY_WB_NORMAL_PLAYER",
	"TXT_KEY_WB_NORMAL_MAP",
	"TXT_KEY_WB_REVEAL_TILE",
	"TXT_KEY_WB_DIPLOMACY",
	"TXT_KEY_WB_REVEAL_ALL",
	"TXT_KEY_WB_UNREVEAL_ALL",
	"TXT_KEY_WB_REGENERATE_MAP",
}

type helpObservation struct {
	hover     *GroundHover
	frame     *gfc.Frame
	modifiers uint32
}
type helpTarget struct {
	popupQueue gfc.PopupQueueHelpContext
	widgetHelp gfc.WidgetHelpText
	indicator  string
	source     gfc.HelpSource
	widget     bool
	action     gfc.WidgetAction
	option     bool
	plot       unsafe.Pointer
	cityBar    uint64
	ground     bool
	modifiers  uint32
}

func (h *services) invalidateHelp() {
	h.setDirty(int32(C.x5_help_dirty_bit()), true)
}

func AdvanceHelpQuarter(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	h.invalidateHelp()
	return nil
}

func RefreshHelpTarget(p gamecore.Provider, o *gfc.Owner) (*gfc.Input, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	var observation helpObservation
	if h.input != nil {
		observation.hover = h.input.hover.Load()
		observation.modifiers = h.input.currentModifiers()
	}
	var hit *gfc.Input
	if observation.hover != nil && observation.hover.Widget != nil && o != nil {
		observation.frame = o.Snapshot()
		if observation.hover.Widget.Frame != h.retiredCityHelpFrame {
			hit = observation.hover.Widget
		}
	}
	if h.helpSeen == observation {
		return hit, nil
	}
	var next helpTarget
	next.modifiers = observation.modifiers
	if hover := observation.hover; hover != nil {
		switch {
		case hover.Widget != nil:
			if hit == nil {
				break
			}
			h.retiredCityHelpFrame = nil
			if event, live := o.HoverAction(hit); live {
				next.widget = true
				next.action = event.Action
				next.widgetHelp = event.WidgetHelp
				next.popupQueue = event.PopupQueue
				next.option = event.Option
				next.source = hit.HelpSource()
			}
		case hover.Active && hover.Indicator != "":
			next.indicator = hover.Indicator
		case hover.Active:
			next.ground = true
			next.cityBar = hover.CityBar
			next.plot, e = h.pickHover(p, hover)
			if e != nil {
				return nil, e
			}
		}
	}
	h.helpSeen = observation
	if h.helpTarget != next {
		h.helpTarget = next
		h.invalidateHelp()
	}
	return hit, nil
}

func WidgetHelpSource(p gamecore.Provider) (gfc.HelpSource, bool, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return gfc.HelpSource{}, false, err
	}

	return h.helpTarget.source, h.worldBuilder && !h.advancedStart, nil
}

func WidgetHelp(p gamecore.Provider, o *gfc.Owner) (string, *gfc.WidgetAction, bool, error) {
	if _, e := RefreshHelpTarget(p, o); e != nil {
		return "", nil, false, e
	}
	h := activeClient.Load().host
	t := h.helpTarget
	if t.indicator != "" {
		return t.indicator, nil, false, nil
	}
	if !t.widget && !t.ground {
		return "", nil, false, nil
	}
	if h.helpRead {
		return "", nil, false, errors.New("recursive SDK help production")
	}
	h.helpRead = true
	defer func() { h.helpRead = false }()
	a := t.action
	flag := t.modifiers&modifierAlt != 0
	var extraKey, pythonHelp string
	if t.widget {
		if a.Type >= 0x28 && a.Type <= 0x36 {
			extraKey = worldBuilderHelpKeys[a.Type-0x28]
		} else if a.Type == 0xa2 {
			extraKey = "TXT_KEY_GLOBEVIEW_TOGGLE"
		} else if a.Type == 0x3a {
			if t.popupQueue.Serial == 0 {
				return "", nil, false, fmt.Errorf("retail extra help for widget %d is unavailable without its native popup owner", a.Type)
			}

			if h.popupQueueHelpOwner(t.popupQueue) == nil {
				return "", nil, false, nil
			}
		}
		if a.Type == 0x3b {
			var err error
			pythonHelp, err = t.widgetHelp.Format()
			if err != nil {
				return "", nil, false, err
			}
		}
		h.usedWidgetData = true
		flag = t.option
	}

	var city unsafe.Pointer
	if t.cityBar != 0 && !h.cityScreen && !h.worldBuilder {
		b := h.entities.liveCityBar(t.cityBar)
		if b == nil {
			return "", nil, false, nil
		}
		var err error
		city, err = b.selectableCity(p)
		if err != nil {
			return "", nil, false, err
		}
	}
	var f C.x5_failure
	var v C.x5_help_result
	if C.x5_screen_help_v2(p.Handle, p.Base, truth(t.widget), C.int(a.Type), C.int(a.Data1), C.int(a.Data2), truth(flag), t.plot, city, &v, &f) == 0 {
		return "", nil, false, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_screen_help_free(v.storage)
	if e := Check(p); e != nil {
		return "", nil, false, e
	}
	if t.widget && a.Type == 0x3a {

		form := h.popupQueueHelpOwner(t.popupQueue)
		if form == nil {
			return "", nil, false, fmt.Errorf("popup owner retired during SDK help: %w", gfc.ErrRetiredScreenInput)
		}
		if C.x5_minimized_popup_help_v1(p.Handle, p.Base, form.call.info, &v, &f) == 0 {
			return "", nil, false, errors.New(C.GoString(&f.text[0]))
		}
		if e := Check(p); e != nil {
			return "", nil, false, e
		}
	}
	text, e := wideText(v.data, v.count)

	if e == nil && t.widget && a.Type == 0x3b {
		text = pythonHelp
	}

	if e == nil && t.widget && a.Type == widgetGlobeLayer && a.Data1 != -1 {
		rows, err := ReadGlobeLayers(p)
		if err != nil {
			return "", nil, false, err
		}
		if a.Data1 < 0 || int64(a.Data1) >= int64(len(rows)) {
			return "", nil, false, fmt.Errorf("globe help ordinal %d outside active registry", a.Data1)
		}
		extraKey = rows[a.Data1].Help
	}
	if e == nil && extraKey != "" {
		var extra string
		extra, e = h.translations.Plain(extraKey)
		if e == nil {
			text += extra
		}
	}
	if t.widget {
		return text, &a, t.option, e
	}
	return text, nil, false, e
}

func (h *services) popupQueueHelpOwner(context gfc.PopupQueueHelpContext) *sdkForm {
	if context.Serial == 0 {
		return nil
	}
	for _, form := range h.forms {
		if form.view.Serial == context.Serial && form.launched && !form.dying && form.view.Minimized && form.view.SDKBuilt && form.call != nil && form.call.info != nil {
			return form
		}
	}
	return nil
}
