//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "saved_map.h"
#include "layout.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type RestoredMap struct {
	Bytes, Width, Height, Plots, Land, Owned, Areas, Assigned, TopLatitude, BottomLatitude int
	WrapX, WrapY                                                                           bool
}

func savedMapLayout(p gamecore.Provider) (save.MapWireLayout, error) {
	var sizes C.x5_map_schema
	var failure C.x5_failure
	if C.x5_saved_map_schema_v1(p.Handle, p.Base, &sizes, &failure) == 0 {
		return save.MapWireLayout{}, errors.New(C.GoString(&failure.text[0]))
	}
	return save.MapWireLayout{
		SDKExtent:       sizes.sdk_extent != 0,
		PlotBattleState: p.SavesPlotBattleState(), Players: int(sizes.players), Teams: int(sizes.teams),
		Yields: int(sizes.yields), UnitAIs: int(sizes.unit_ais), Directions: int(sizes.directions),
		Builds: int(sizes.builds), CultureLevels: int(sizes.cultures), Invisibles: int(sizes.invisibles),
		Bonuses: int(sizes.bonuses), Improvements: int(sizes.improvements), FreeIndexMask: int(sizes.free_mask),
		Fields: save.MapFields{
			AxisWords: int(sizes.axis_words), CultureBytes: int(sizes.culture_bytes), WallBytes: int(sizes.wall_bytes),
			OwnershipBytes: int(sizes.ownership_bytes), BonusBytes: int(sizes.bonus_bytes),
			CultureRows: int(sizes.culture_rows), CivRows: int(sizes.civ_rows),
			FaithRows: int(sizes.faith_rows), RegionBytes: int(sizes.region_bytes),
			CheckVersion: sizes.check_version != 0, MaxVersion: uint32(sizes.max_version), PlotVersion: uint32(sizes.plot_version),
			RiverBytes: int(sizes.river_bytes), ExtraFlags: int(sizes.extra_flags), UnsignedCounts: sizes.unsigned_counts != 0,
			Aids: int(sizes.aids), Detriments: int(sizes.detriments), Domains: int(sizes.domains),
		},
	}, nil
}

func RestoreSavedMap(p gamecore.Provider) (result RestoredMap, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	if h.cold == nil || h.cold.gameBytes == 0 || h.cold.mapBytes != 0 || h.mapScript == nil {
		return result, errors.New("saved map requires the completed cold Game.read and current interpreter")
	}
	layout, err := savedMapLayout(p)
	if err != nil {
		return result, err
	}
	var failure C.x5_failure
	remaining := h.cold.envelope.World[h.cold.gameBytes:]
	span, err := save.MapExtent(remaining, layout)
	if err != nil {
		return result, fmt.Errorf("saved CvMap layout: %w", err)
	}
	in := &initInput{reader: save.NewReader(remaining[:span.Bytes])}
	token := cgo.NewHandle(in)
	defer token.Delete()
	if err = h.signs.begin(activeClient.Load().token); err != nil {
		return result, err
	}
	var owned C.int32_t
	var mapState C.x5_layout
	ok := C.x5_read_saved_map_v1(p.Handle, p.Base, C.uintptr_t(token), &owned, &failure)
	if in.err != nil {
		err = in.err
	} else if ok == 0 {
		err = errors.New(C.GoString(&failure.text[0]))
	} else if !layout.SDKExtent && in.reader.Left() != 0 {
		err = fmt.Errorf("SDK map read ended %d bytes before its confirmed boundary", in.reader.Left())
	} else if err = Check(p); err == nil && C.x5_layout_observe_v1(p.Handle, p.Base, &mapState, &failure) == 0 {
		err = errors.New(C.GoString(&failure.text[0]))
	}
	if layout.SDKExtent {
		span = save.MapSpan{Bytes: span.Bytes - in.reader.Left(), Width: int(mapState.grid_width), Height: int(mapState.grid_height), Areas: int(mapState.areas)}
	}
	if err == nil && (int(mapState.grid_width) != span.Width || int(mapState.grid_height) != span.Height ||
		int(mapState.plots) != span.Width*span.Height || int(mapState.areas) != span.Areas || mapState.plots != mapState.assigned) {
		err = errors.New("restored SDK map disagrees with the saved grid or area assignments")
	}
	if err != nil {
		h.fail(err)
		return result, err
	}
	h.cold.mapBytes = span.Bytes
	h.cold.mapPlots = int(mapState.plots)
	return RestoredMap{Bytes: span.Bytes, Width: span.Width, Height: span.Height, Plots: int(mapState.plots), Land: int(mapState.land), Owned: int(owned), Areas: int(mapState.areas), Assigned: int(mapState.assigned), TopLatitude: int(mapState.latitude_top), BottomLatitude: int(mapState.latitude_bottom), WrapX: mapState.wrap_x != 0, WrapY: mapState.wrap_y != 0}, nil
}
