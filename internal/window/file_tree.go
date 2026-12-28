//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "file_tree.h"
#include "font.h"
*/
import "C"
import (
	"bonasusx5/internal/gfc"
	"errors"
	"math"
	"runtime/cgo"
	"unsafe"
)

func (s *scene) fileTreeItem(tree, parent nodeRef) nodeRef {
	if s.err != nil {
		return nil
	}
	var ptr unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_file_tree_item(s.w.native, unsafe.Pointer(tree), unsafe.Pointer(parent), &ptr, &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
	return nodeRef(ptr)
}
func (s *scene) fileTreeIcon(item nodeRef, icon cachedTexture) {
	if s.err != nil {
		return
	}
	var fail C.x5_win_error
	if C.x5_file_tree_icon(s.w.native, unsafe.Pointer(item), icon.ref, &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
}
func (s *scene) fileTreeSignal(tree nodeRef, sig string, kind int, h cgo.Handle) {
	if s.err != nil {
		return
	}
	name := C.CString(sig)
	defer C.free(unsafe.Pointer(name))
	var fail C.x5_win_error
	if C.x5_file_tree_bind(s.w.native, unsafe.Pointer(tree), name, C.uintptr_t(h), C.int(kind), &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
}
func (s *scene) fileTreePanel(tree nodeRef) {
	if s.err != nil {
		return
	}
	var fail C.x5_win_error
	if C.x5_file_tree_empty_panel(s.w.native, unsafe.Pointer(tree), &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
}
func (s *scene) fileTablePaint() error {
	if !s.tree.statefulControls() {
		return s.err
	}
	var fail C.x5_win_error
	var active C.int
	if C.x5_button_window_focus(s.w.native, unsafe.Pointer(s.tree.root), &active, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	return s.tree.paintControls(s, active != 0)
}

//export x5_go_tree_signal
func x5_go_tree_signal(token C.uintptr_t, kind C.int, item unsafe.Pointer, collapsed C.int) {
	tables := cgo.Handle(token).Value().(*fileTables)
	if tables.quiet {
		if worldLoadTraceEnabled && int(kind) == fileRowAccepted {
			observeWorldLoad("Window", "native-activation-ignored", map[string]any{"Reason": "quiet", "Kind": int(kind), "Directory": tables.dir})
		}
		return
	}
	entry, ok := tables.items[nodeRef(item)]
	if !ok {
		if worldLoadTraceEnabled && int(kind) == fileRowAccepted {
			observeWorldLoad("Window", "native-activation-ignored", map[string]any{"Reason": "unknown-item", "Kind": int(kind), "Directory": tables.dir})
		}
		return
	}
	tables.pending = append(tables.pending, fileTableEvent{kind: int(kind), path: entry, directory: tables.dir, collapsed: collapsed != 0, onVolume: tables.computer.directories[entry] == nodeRef(item)})
	if worldLoadTraceEnabled && int(kind) == fileRowAccepted {
		observeWorldLoad("Window", "native-activation-queued", map[string]any{"Kind": int(kind), "Path": entry, "Directory": tables.dir})
	}
}

func (s *scene) fileTreeArea(tree, item nodeRef) ([4]float32, bool, error) {
	var area [4]C.float
	var selected C.int
	var fail C.x5_win_error
	if C.x5_file_tree_row(s.w.native, unsafe.Pointer(tree), unsafe.Pointer(item), &area[0], &selected, &fail) == 0 {
		return [4]float32{}, false, errors.New(C.GoString(&fail.text[0]))
	}
	var out [4]float32
	for i, v := range area {
		n := float64(v)
		if n < math.MinInt32 || n > math.MaxInt32 || math.IsNaN(n) {
			return [4]float32{}, false, errors.New("native TreeItem bounds exceed GFC coordinates")
		}
		out[i] = float32(n)
	}
	return out, selected != 0, nil
}

func (s *scene) fileTreeRow(tree nodeRef) (gfc.Rect, bool, error) {
	a, selected, err := s.fileTreeArea(tree, nil)
	return gfc.Rect{X: int32(a[0]), Y: int32(a[1]), Width: int32(a[2]), Height: int32(a[3])}, selected, err
}
func (s *scene) fileTreeFont(n nodeRef, face *screenFont) {
	ref := nodeRef(C.x5_font_ref(s.w.native, face.resource))
	s.set(n, "add_theme_font_override", "font", ref)
	s.set(n, "add_theme_font_size_override", "font_size", face.info.Face.Size)
}

func (s *scene) fileTreeOffsets(tree nodeRef) [2]float32 {
	raw := s.vector2(tree, "get_scroll")
	offset := [2]float32{raw.X, raw.Y}
	for _, v := range offset {
		if !(v >= 0 && float64(v) <= math.MaxInt32) {
			s.err = errors.New("native Tree scroll exceeds GFC coordinates")
			return [2]float32{}
		}
	}
	return offset
}
