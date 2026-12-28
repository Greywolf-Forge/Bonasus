//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "saved_statistics.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type RestoredStatistics struct {
	Map                                                 string
	Bytes, Era, UnitTypes, BuildingTypes, ReligionTypes int
}

func (h *services) clearSavedStatistics(p gamecore.Provider) error {
	if h.cold == nil || !h.cold.statistics {
		return nil
	}
	var diag C.x5_failure
	if C.x5_reset_saved_statistics_v1(p.Handle, p.Base, &diag) == 0 {
		return errors.New(C.GoString(&diag.text[0]))
	}
	return nil
}

func RestoreSavedStatistics(p gamecore.Provider) (r RestoredStatistics, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return r, err
	}
	if h.cold == nil || h.cold.playerBytes == 0 || h.cold.statistics {
		return r, errors.New("saved statistics require freshly restored players")
	}
	c := h.cold
	buf := c.envelope.World[c.gameBytes+c.mapBytes+c.teamBytes+c.playerBytes:]
	in := &initInput{reader: save.NewReader(buf)}
	t := cgo.NewHandle(in)
	defer t.Delete()
	c.statistics = true
	var out C.x5_saved_stats
	var diag C.x5_failure
	ok := C.x5_read_saved_statistics_v1(p.Handle, p.Base, C.uintptr_t(t), &out, &diag)
	defer C.free(unsafe.Pointer(out._map))
	switch {
	case in.err != nil:
		err = in.err
	case ok == 0:
		err = errors.New(C.GoString(&diag.text[0]))
	case in.reader.Left() != 0:
		err = fmt.Errorf("%d bytes remain after original SDK statistics", in.reader.Left())
	case uint64(out.count) > math.MaxInt:
		err = errors.New("SDK statistic map name length outside address space")
	default:
		err = Check(p)
	}
	if err == nil {
		r.Map, err = h.codePage.Decode(unsafe.Slice((*byte)(unsafe.Pointer(out._map)), int(out.count)))
	}
	if err != nil {
		h.fail(err)
		return RestoredStatistics{}, err
	}

	h.walls = wallState{}
	h.lines = strategyLines{}
	r.Bytes = len(buf)
	r.Era = int(out.era)
	r.UnitTypes = int(out.units)
	r.BuildingTypes = int(out.buildings)
	r.ReligionTypes = int(out.religions)
	return r, nil
}

type VictoryReport struct {
	Turn, Winner, Victory, GameState int
	Type                             string
}

//export x5_report_statistics
func x5_report_statistics(token C.uintptr_t) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	p := activeClient.Load().provider
	var v C.x5_victory_stat
	var f C.x5_failure
	if C.x5_victory_stat_v1(p.Handle, p.Base, &v, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
		return
	}

	if v.multiplayer != 0 || v.reporting != 0 {
		h.fail(errors.New("online statistic reporting requires a multiplayer transport"))
		return
	}
	if v.victory >= 0 && v._type == nil {
		h.fail(errors.New("SDK victory statistic has no Info type"))
		return
	}
	h.victoryReport = &VictoryReport{int(v.turn), int(v.winner), int(v.victory), int(v.state), C.GoString(v._type)}
}
