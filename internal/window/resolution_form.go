//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
	"time"
)

type resolutionChild struct {
	expected                   [2]int32
	verifying                  time.Time
	serial                     uint64
	panel, shield              nodeRef
	rows                       [2]nodeRef
	surface                    *formSurface
	first                      time.Time
	reported, expired, focused bool
}

func (t *DialogTree) observeResolutionChild() error {
	if err := t.nativeError(); err != nil {
		return err
	}
	d := t.resolutionChild
	if d == nil || d.expired {
		return nil
	}
	if d.reported {
		if time.Since(d.first).Milliseconds() > 15000 {
			d.expired = true
			t.window.input.Post(gfc.Input{Frame: t.frame, FormShown: &gfc.FormShown{Serial: d.serial, Expired: true}})
		}
		return nil
	}
	if t.window.input == nil {
		return errors.New("resolution confirmation has no input owner")
	}
	if d.verifying.IsZero() {
		d.verifying = time.Now()
	}

	if time.Since(d.verifying) > 5*time.Second {
		d.expired = true
		t.window.input.Post(gfc.Input{Frame: t.frame, FormShown: &gfc.FormShown{Serial: d.serial, Failed: true}})
		return nil
	}
	s := scene{w: t.window, tree: t}
	observed, e := t.window.ObserveExtent(nil)
	if e != nil {
		return e
	}
	if !observed.Matches(int(d.expected[0]), int(d.expected[1]), false) || s.integer(d.panel, "is_visible_in_tree") == 0 {
		return s.err
	}
	if d.first.IsZero() {
		d.first = time.Now()
	}
	if !d.focused {
		s.set(d.shield, "grab_focus")
		if !s.checkNativeGuard() {
			return s.err
		}
		d.focused = true
	}
	if d.surface == nil || d.surface.flow == nil {
		return errors.New("resolution confirmation has no authored layout")
	}
	if d.surface.art == nil {
		return s.err
	}
	shield := s.observedRect(d.shield)
	panel := s.observedRect(d.panel)
	inside := func(inner, outer [4]float32) bool {
		return inner[2] > 0 && inner[3] > 0 && inner[0] >= outer[0] && inner[1] >= outer[1] && inner[0]+inner[2] <= outer[0]+outer[2] && inner[1]+inner[3] <= outer[1]+outer[3]
	}
	if d.surface.position == nil || !d.surface.position.set ||
		panel != [4]float32{float32(d.surface.position.x), float32(d.surface.position.y), float32(d.surface.flow.width), float32(d.surface.flow.height)} ||
		shield != [4]float32{0, 0, float32(d.expected[0]), float32(d.expected[1])} || !inside(panel, shield) {
		return s.err
	}
	var above [4]float32
	for i, node := range d.rows {
		if node == nil {
			return errors.New("resolution confirmation missing source row")
		}
		row := s.observedRect(node)
		if s.integer(node, "is_visible_in_tree") == 0 || s.integer(node, "is_disabled") != 0 || !inside(row, panel) || (i != 0 && row[1] < above[1]+above[3]) {
			return s.err
		}
		above = row
	}
	if s.err != nil {
		return s.err
	}
	d.reported = true
	t.window.input.Post(gfc.Input{Frame: t.frame, FormShown: &gfc.FormShown{Serial: d.serial, At: d.first}})
	return nil
}
