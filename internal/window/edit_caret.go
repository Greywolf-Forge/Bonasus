//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "edit_caret.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"unsafe"

	"bonasusx5/internal/gfc/theme"
)

type editCaret struct {
	descriptor theme.EditInsertCaret
	skinID     uint64
	texture    SceneTexture
	pending    string
}

type editCaretSnapshot struct {
	Serial, SkinRevision, CurrentSkinRevision          int64
	SkinID, CurrentSkinID                              uint64
	ScalarIndex                                        int64
	Available, Eligible, HasRect, SkinDrawCalled       bool
	PhaseOn, CaretAllowed, DragForce, UsingPlaceholder bool
	NativeRect, SkinRect                               [4]float64
	Reason                                             string
}

func uniformInsertCaret(p theme.EditInsertCaret) ([]theme.PanelLayer, string) {
	base := p.Skins["Default"]
	if !base.Present {
		return nil, "primitive Default caret is outside the bitmap profile"
	}
	for _, name := range []string{"Inactive", "Disable"} {
		state := p.Skins[name]
		if !state.Present {
			state = base
		}
		if !slices.Equal(state.Layers, base.Layers) {
			return nil, "different caret skins require source Control activity"
		}
	}
	if p.Size[0] <= 0 || (p.Size[1] != -1 && p.Size[1] <= 0) || p.Extent != [4]int32{} {
		return nil, "automatic width or nonzero extent requires another caret geometry profile"
	}
	for _, n := range []int32{p.Size[0], p.Size[1], p.Offset[0], p.Offset[1]} {
		if float64(float32(n)) != float64(n) {
			return nil, "caret metadata exceeds the native exact pixel range"
		}
	}
	if len(base.Layers) > 1 {
		return nil, "caret requires an empty skin or one source bitmap layer"
	}
	return base.Layers, ""
}

func insertCaretRegion(p theme.EditInsertCaret, l theme.PanelLayer, width, height uint32) ([4]int32, string) {
	if width == 0 || height == 0 || width > math.MaxInt32 || height > math.MaxInt32 ||
		l.Columns != 1 || l.Rows != 1 || l.Column != 0 || l.Row != 0 ||
		l.Indent != [4]int{} || l.Center != theme.BitmapTile || l.Sides != theme.BitmapScale ||
		l.Clip != theme.ClipCut || l.HiddenSides || l.Add || l.Overwrite || l.SignedRGB ||
		l.EmptyLeft || l.EmptyRight || l.Margin[0] != 0 || l.Margin[2] != 0 ||
		l.Margin[1] < 0 || l.Margin[3] < 0 ||
		int64(l.Margin[1])+int64(l.Margin[3]) >= int64(height) || p.Size[0] != int32(width) {
		return [4]int32{}, "caret requires an unscaled-width CENTER_TILE/BlendSource layer with vertical caps"
	}
	if p.Size[1] > 0 && int64(p.Size[1]) < int64(l.Margin[1])+int64(l.Margin[3]) {
		return [4]int32{}, "caret height collapses its authored source margins"
	}

	return [4]int32{0, 0, int32(width), int32(height)}, ""
}

func (s *scene) bindInsertCaret(node nodeRef, p theme.EditInsertCaret, tex *cachedTexture, region [4]int32, layer *theme.PanelLayer) (uint64, error) {
	if !s.checkNativeGuard() {
		return 0, s.err
	}
	var size, offset [2]C.int32_t
	var extent, area, margins [4]C.int32_t
	color := [4]C.float{1, 1, 1, 1}
	for i := range 2 {
		size[i], offset[i] = C.int32_t(p.Size[i]), C.int32_t(p.Offset[i])
	}
	for i := range 4 {
		extent[i], area[i] = C.int32_t(p.Extent[i]), C.int32_t(region[i])
		if layer != nil {
			margins[i] = C.int32_t(layer.Margin[i])
			color[i] = C.float(float32(layer.Modulate[i]) / 255)
		}
	}
	var texture *C.x5_texture
	if tex != nil {
		texture = tex.ref
	}
	var id C.uint64_t
	var failure C.x5_win_error
	var ok C.int
	callErr := s.w.withNativeCall(func() {
		ok = C.x5_edit_caret_bind(s.w.native, unsafe.Pointer(node), texture, &area[0], &margins[0], &color[0], &size[0], &offset[0], &extent[0], &id, &failure)
	})
	var err error
	if ok == 0 {
		err = fmt.Errorf("bind insert caret: %s", C.GoString(&failure.text[0]))
	}
	s.checkNativeGuard()
	return uint64(id), errors.Join(err, callErr, s.err)
}

func (s *scene) mountInsertCaret(node nodeRef, style theme.Style) (editCaret, error) {
	var v editCaret
	for _, method := range []string{"set_x5_insert_caret_skin", "clear_x5_insert_caret_skin", "get_x5_insert_caret_snapshot"} {
		if s.integer(node, "has_method", method) == 0 {
			v.pending = "provider lacks passive insert-caret capability"
			return v, s.err
		}
	}
	p, err := style.EditInsertCaret()
	if err != nil {

		v.pending = "THM insert-caret descriptor refused: " + err.Error()
		return v, nil
	}
	v.descriptor = p
	layers, pending := uniformInsertCaret(p)
	if pending != "" {
		v.pending = pending
		return v, nil
	}
	var tex *cachedTexture
	var layer *theme.PanelLayer
	var region [4]int32
	if len(layers) == 1 {
		layer = &layers[0]
		loaded, loadErr := s.w.themeImage(*layer)
		if loadErr != nil {
			return v, loadErr
		}
		region, pending = insertCaretRegion(p, *layer, loaded.info.Width, loaded.info.Height)
		if pending != "" {
			v.pending = pending
			return v, nil
		}
		tex, v.texture = &loaded, loaded.info
	}

	if s.integer(node, "has_focus") != 0 {
		return v, errors.New("insert caret must mount before native focus")
	}
	v.skinID, err = s.bindInsertCaret(node, p, tex, region, layer)
	if err != nil {
		return v, err
	}
	if p.BlinkMilliseconds > 0 {
		s.set(node, "set_caret_blink_interval", float64(p.BlinkMilliseconds)/1000)
	}
	s.set(node, "set_caret_blink_enabled", p.BlinkMilliseconds > 0)
	v.pending = "insert-caret paint covers empty/printable-ASCII LTR; Unicode, IME, drag, secret/read-only and split carets retain native paint"
	return v, s.err
}

func (s *scene) insertCaretSnapshot(node nodeRef) (editCaretSnapshot, error) {
	var out editCaretSnapshot
	if !s.checkNativeGuard() {
		return out, s.err
	}
	var raw C.x5_edit_caret_snapshot
	var failure C.x5_win_error
	var ok C.int
	callErr := s.w.withNativeCall(func() { ok = C.x5_edit_caret_read(s.w.native, unsafe.Pointer(node), &raw, &failure) })
	var err error
	if ok == 0 {
		err = fmt.Errorf("read insert caret: %s", C.GoString(&failure.text[0]))
	}
	s.checkNativeGuard()
	if err = errors.Join(err, callErr, s.err); err != nil {
		return out, err
	}
	out.Serial, out.SkinRevision, out.CurrentSkinRevision = int64(raw.serial), int64(raw.skin_revision), int64(raw.current_skin_revision)
	out.SkinID, out.CurrentSkinID, out.ScalarIndex = uint64(raw.skin_id), uint64(raw.current_skin_id), int64(raw.scalar_index)
	out.Available, out.Eligible, out.HasRect, out.SkinDrawCalled = raw.available != 0, raw.eligible != 0, raw.has_rect != 0, raw.skin_draw_called != 0
	out.PhaseOn, out.CaretAllowed, out.DragForce, out.UsingPlaceholder = raw.phase_on != 0, raw.caret_allowed != 0, raw.drag_force != 0, raw.using_placeholder != 0
	for i := range 4 {
		out.NativeRect[i], out.SkinRect[i] = float64(raw.native_rect[i]), float64(raw.skin_rect[i])
	}
	out.Reason = C.GoString(&raw.reason[0])
	return out, nil
}
