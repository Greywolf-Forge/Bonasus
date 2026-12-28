//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "brush.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"errors"
	"unsafe"
)

type BrushPage int

const (
	ASCity         BrushPage = C.X5_AS_CITY
	ASUnit         BrushPage = C.X5_AS_UNIT
	ASImprovement  BrushPage = C.X5_AS_IMPROVEMENT
	ASVisibility   BrushPage = C.X5_AS_VISIBILITY
	ASTech         BrushPage = C.X5_AS_TECH
	WBUnit         BrushPage = C.X5_WB_UNIT
	WBBuilding     BrushPage = C.X5_WB_BUILDING
	WBTech         BrushPage = C.X5_WB_TECH
	WBImprovement  BrushPage = C.X5_WB_IMPROVEMENT
	WBBonus        BrushPage = C.X5_WB_BONUS
	WBTerrain      BrushPage = C.X5_WB_TERRAIN
	WBTerritory    BrushPage = C.X5_WB_TERRITORY
	WBPromotion    BrushPage = C.X5_WB_PROMOTION
	WBCityBuilding BrushPage = C.X5_WB_CITY_BUILDING
	WBReligion     BrushPage = C.X5_WB_RELIGION
	WBHolyCity     BrushPage = C.X5_WB_HOLY_CITY
	WBCorporation  BrushPage = C.X5_WB_CORPORATION
	WBHeadquarters BrushPage = C.X5_WB_HEADQUARTERS
)

func BrushPalette(p gamecore.Provider, page BrushPage) ([4][]gfc.Brush, error) {
	var groups [4][]gfc.Brush
	h, e := postMenuOwner(p)
	if e != nil {
		return groups, e
	}
	var d C.x5_brush_data
	var f C.x5_failure
	if C.x5_brush_page_v1(p.Handle, p.Base, C.int(page), &d, &f) == 0 {
		return groups, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_brush_free(d.owner)
	if e = Check(p); e != nil {
		return groups, e
	}
	n := 0
	for _, v := range d.counts {
		n += int(v)
	}
	raw := unsafe.Slice(d.rows, n)
	for i, k := range d.counts {
		rows := make([]gfc.Brush, 0, int(k))
		for _, r := range raw[:int(k)] {
			help, e := wideText(r.help, r.length)
			if e != nil {
				return groups, e
			}
			btn, e := h.codePage.Decode([]byte(C.GoString(r.button)))
			if e != nil {
				return groups, e
			}
			rows = append(rows, gfc.Brush{ID: int32(r.id), Help: help, Button: btn})
		}
		groups[i] = rows
		raw = raw[int(k):]
	}
	return groups, nil
}
