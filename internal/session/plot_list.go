//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "plot_list.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
	"image"
	"math"
	"unsafe"
)

func SetPlotListButtons(p gamecore.Provider, count int) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if count < 0 || count > math.MaxInt32 {
		return errors.New("invalid SDK plot list button count")
	}
	if h.plotButtons != int32(count) {
		h.plotButtons = int32(count)
		h.dirtyPlotList()
	}
	return nil
}
func (h *services) dirtyPlotList() {
	if h.interfaceBits == nil {
		h.interfaceBits = make(map[int32]bool)
	}
	h.interfaceBits[int32(C.x5_plot_dirty_bit())] = true
}
func (h *services) verifyPlotColumn(p gamecore.Provider) error {
	if err := h.refreshPlotLayout(p); err != nil {
		return err
	}
	var v C.x5_plot_list
	var f C.x5_failure
	if C.x5_plot_list_read(p.Handle, p.Base, C.int(h.plotButtons), &v, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(v.selected))
	if v.buttons <= 0 || v.rows <= 0 {
		return errors.New("SDK plot list dimensions must be positive")
	}
	capacity := int64(v.buttons) * int64(v.rows)
	column := int64(h.plotColumn)
	for i, selected := range unsafe.Slice(v.selected, int(v.count)) {
		if selected == 0 {
			continue
		}
		low := int64(i) - capacity + 1
		if column < low {
			column = low
			break
		}
		if int64(i) < column {
			column = int64(i)
			break
		}
	}
	if int64(v.count) <= capacity {
		column = 0
	}
	if column > math.MaxInt32 {
		return errors.New("plot list column exceeds SDK int32")
	}
	if int32(column) != h.plotColumn {
		h.plotColumn = int32(column)
		h.dirtyPlotList()
	}
	return Check(p)
}

//export x5_plot_column
func x5_plot_column(token C.uintptr_t, op, delta C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	switch op {
	case C.X5_PLOT_VERIFY:
		if err := h.verifyPlotColumn(activeClient.Load().provider); err != nil {
			h.fail(err)
		}
	case C.X5_PLOT_OFFSET:
		offset, err := h.plotMetrics(activeClient.Load().provider, true)
		if err != nil {
			h.fail(err)
		}
		return C.int(offset)
	case C.X5_PLOT_READ:
	case C.X5_PLOT_CHANGE:
		next := int64(h.plotColumn) + int64(delta)
		if next < math.MinInt32 || next > math.MaxInt32 {
			h.fail(errors.New("plot list change exceeds SDK int32"))
			return 0
		}
		if int32(next) != h.plotColumn {
			h.plotColumn = max(0, int32(next))
			h.dirtyPlotList()
		}
	default:
		h.fail(errors.New("unknown SDK plot list operation"))
	}
	return C.int(h.plotColumn)
}

func (h *services) refreshPlotLayout(p gamecore.Provider) error {
	if !h.plotLayoutReady {
		return nil
	}
	v, err := h.python.call("CvScreensInterface", "numPlotListButtons", nil, ScalarCall)
	if err != nil {
		return err
	}
	buttons := 0
	if v.Called && v.Written && v.Value > 0 {
		buttons = int(v.Value)
	}
	return SetPlotListButtons(p, buttons)
}

func (h *services) plotMetrics(p gamecore.Provider, offset bool) (int32, error) {
	if offset {
		if err := h.refreshPlotLayout(p); err != nil {
			return 0, err
		}
	}
	var v C.x5_plot_metrics
	var f C.x5_failure
	if C.x5_plot_list_metrics(p.Handle, p.Base, C.int(h.plotButtons), &v, &f) == 0 {
		return 0, errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return 0, err
	}
	if !offset {
		return int32(v.visible), nil
	}
	return plotListOffset(int32(v.buttons), int32(v.rows), int32(v.visible), h.cityScreen)
}

func (h *services) cachePlotUnits(p gamecore.Provider, x, y int32) error {
	var raw *C.x5_plot_unit_id
	var count C.size_t
	var f C.x5_failure
	if C.x5_plot_list_cache(p.Handle, p.Base, C.int(x), C.int(y), &raw, &count, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(raw))
	if err := Check(p); err != nil {
		return err
	}
	list := make([]selectedObject, int(count))
	for i, u := range unsafe.Slice(raw, int(count)) {
		list[i] = selectedObject{int32(u.owner), int32(u.id)}
	}
	h.cachedPlotUnits = list
	return nil
}

func (h *services) updateFoundingBorder(p gamecore.Provider) error {
	layers := h.plots.layers
	if layers == nil {
		return nil
	}
	layer := int32(C.x5_founding_layer())
	layers.ClearBorders(layer)
	var cells C.x5_founding_cells
	var failure C.x5_failure
	if C.x5_founding_area(p.Handle, p.Base, &cells, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	color := [4]float32{float32(cells.rgba[0]), float32(cells.rgba[1]), float32(cells.rgba[2]), float32(cells.rgba[3])}
	for _, cell := range cells.cells[:cells.count] {
		if err := layers.Fill(int32(cell.x), int32(cell.y), layer, color); err != nil {
			return err
		}
	}
	return nil
}

//export x5_update_founding
func x5_update_founding(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if err := h.updateFoundingBorder(activeClient.Load().provider); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

func MinimapSelection(p gamecore.Provider) (image.Point, bool, error) {
	if err := Check(p); err != nil {
		return image.Point{}, false, err
	}
	var x, y C.int32_t
	var f C.x5_failure
	if C.x5_selected_plot_xy_v1(p.Handle, p.Base, &x, &y, &f) == 0 {
		return image.Point{}, false, errors.New(C.GoString(&f.text[0]))
	}
	return image.Pt(int(x), int(y)), x >= 0 && y >= 0, Check(p)
}
