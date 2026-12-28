//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "portrait.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type spaceShipKey struct{ kind, project, part, art int32 }
type spaceShipRow struct {
	key         spaceShipKey
	file, node  string
	axis, event int32
}

func CaptureSpaceShipPreview(p gamecore.Provider, project, art int32) (gfc.ModelGraphic, error) {
	var result gfc.ModelGraphic
	h, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	var part, n C.int
	var fail C.x5_failure
	if C.x5_ship_request_v1(p.Handle, p.Base, C.int32_t(project), &part, &n, &fail) == 0 {
		return result, errors.New(C.GoString(&fail.text[0]))
	}
	if err := h.loadShipRows(p, n); err != nil {
		return result, err
	}
	find := h.shipRowIndex
	file := find(spaceShipKey{1, -1, -1, -1})
	component := find(spaceShipKey{10, project, int32(part), art})
	row := h.shipRows[component]
	result.Ship = &gfc.SpaceShipPreview{Project: project, Part: int32(part), Art: art, UpAxis: row.axis, FileRow: file, ComponentRow: component, KFM: h.shipRows[file].file, Node: row.node}
	return result, nil
}

func (h *services) loadShipRows(p gamecore.Provider, n C.int) error {
	var fail C.x5_failure
	if n <= 0 {
		return errors.New("empty active spaceship catalog")
	}
	if len(h.shipRows) != int(n) {
		raw := make([]C.x5_ship_row, int(n))
		if C.x5_ship_rows_v2(p.Handle, p.Base, &raw[0], n, &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		rows := make([]spaceShipRow, len(raw))
		for i, v := range raw {
			file, err := h.codePage.Decode([]byte(C.GoString(v.file)))
			if err != nil {
				return err
			}
			node, err := h.codePage.Decode([]byte(C.GoString(v.node)))
			if err != nil {
				return err
			}
			rows[i] = spaceShipRow{spaceShipKey{int32(v.kind), int32(v.project), int32(v.part), int32(v.art)}, file, node, int32(v.axis), int32(v.event)}
		}
		h.shipRows = rows
	}
	return nil
}
func (h *services) shipRowIndex(k spaceShipKey) int {
	for i, row := range h.shipRows {
		if row.key == k {
			return i
		}
	}
	return 0
}
