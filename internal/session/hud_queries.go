//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "hud_queries.h"
#include "saved_statistics.h"
#include "selection.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"fmt"
)

var hudQueries = map[string]int{"prepareActionCache": C.X5_HUDQ_PREPARE_ACTIONS, "getNumOrdersQueued": C.X5_HUDQ_ORDER_COUNT, "getOrderNodeType": C.X5_HUDQ_ORDER_KIND, "getOrderNodeData1": C.X5_HUDQ_ORDER_DATA1, "getOrderNodeSave": C.X5_HUDQ_ORDER_SAVE, "mirrorsSelectionGroup": C.X5_HUDQ_MIRRORS, "shouldDisplayReturn": C.X5_HUDQ_RETURN, "shouldDisplayWaitingOthers": C.X5_HUDQ_WAIT_OTHERS, "shouldDisplayEndTurn": C.X5_HUDQ_END, "shouldDisplayWaitingYou": C.X5_HUDQ_WAIT_YOU, "shouldDisplayEndTurnButton": C.X5_HUDQ_END_BUTTON, "shouldDisplayFlag": C.X5_HUDQ_FLAG, "shouldDisplayUnitModel": C.X5_HUDQ_UNIT_MODEL, "shouldShowResearchButtons": C.X5_HUDQ_RESEARCH, "getEndTurnState": C.X5_HUDQ_END_STATE}

var playerStatistics = map[string]int32{
	"getPlayerNumCitiesBuilt":    C.X5_STAT_CITIES_BUILT,
	"getPlayerNumCitiesRazed":    C.X5_STAT_CITIES_RAZED,
	"getPlayerReligionFounded":   C.X5_STAT_RELIGION_FOUNDED,
	"getPlayerNumUnitsBuilt":     C.X5_STAT_UNITS_BUILT,
	"getPlayerNumUnitsKilled":    C.X5_STAT_UNITS_KILLED,
	"getPlayerNumUnitsLost":      C.X5_STAT_UNITS_LOST,
	"getPlayerNumBuildingsBuilt": C.X5_STAT_BUILDINGS_BUILT,
	"getPlayerNumGoldenAges":     C.X5_STAT_GOLDEN_AGES,
	"getPlayerTimePlayed":        C.X5_STAT_TIME_PLAYED,
}

func HUDQuery(p gamecore.Provider, name string, index, extra int32) (first, second int32, err error) {
	if err := Check(p); err != nil {
		return 0, 0, err
	}
	h := activeClient.Load().host

	switch name {
	case "hasMapCamera":

		return int32(truth(h.mappedClient)), 0, nil
	case "isScoresVisible":
		return int32(truth(!h.score.hidden)), 0, nil
	case "isScoresMinimized":
		return int32(truth(h.score.minimized)), 0, nil
	case "toggleYieldVisibleMode":
		return 0, 0, h.toggleYieldVisibility(p)
	case "toggleBareMapMode":
		return 0, 0, h.toggleBareMap()
	case "toggleScoresVisible":
		return 0, 0, h.toggleScoreVisibility()
	case "toggleScoresMinimized":
		h.toggleScoreMinimized()
		return 0, 0, nil
	case "shiftKey":
		return h.input.modifier(modifierShift), 0, nil
	case "ctrlKey":
		return h.input.modifier(modifierControl), 0, nil
	case "altKey":
		return h.input.modifier(modifierAlt), 0, nil
	case "cameraBaseTurn", "cameraBasePitch", "cameraSetBaseTurn", "cameraSetBasePitch",
		"cameraTurnLeft", "cameraTurnRight", "cameraZoomIn", "cameraZoomOut":
		return h.scriptCamera(p, name, index)
	case "renderReceiver", "readRenderBit", "setRenderBit", "clearRenderBit":
		return h.renderQuery(name, index, extra)
	case "getHeadSelectedCity", "isCitySelection", "isOneCitySelected", "isCitySelected":
		return (citySelection{p, h}).query(name, selectedObject{index, extra})
	case "getHeadSelectedUnit", "getSelectionUnit":

		if name == "getHeadSelectedUnit" {
			index = 0
		}
		if index < 0 || int(index) >= len(h.selected) {
			return -1, -1, nil
		}
		unit := h.selected[index]
		return unit.owner, unit.id, nil
	case "getLengthSelectionList":
		return int32(len(h.selected)), 0, nil
	}
	if err := h.requirePostMenu(); err != nil {
		return 0, 0, err
	}
	switch name {
	case "setBusy":
		return 0, 0, h.setBusy(p, index != 0)
	case "isLeftMouseDown", "isRightMouseDown":
		var mask uint32 = 1
		if name == "isRightMouseDown" {
			mask = 2
		}
		return int32(truth(h.input.buttonMask()&mask != 0)), 0, nil
	case "isMouseOverGameSurface":
		hit := h.currentHover()
		return int32(truth(hit != nil && hit.Active)), 0, nil
	case "setFocusToCVG":
		if h.input != nil {
			h.input.requestGroundFocus.Store(true)
		}
		return 0, 0, nil
	case "isInAdvancedStart":
		return int32(truth(h.advancedStart)), 0, nil
	case "getCurrentOption":
		if h.globeLayers == nil || index < 0 || int(index) >= len(h.globeLayers.options) {
			return 0, 0, errors.New("empty or unavailable globe layer")
		}
		return int32(h.globeLayers.options[index]), 0, nil
	case "getCurrentLayerID":
		if h.globeLayers == nil {
			return 0, 0, errors.New("globe layer manager is not initialized")
		}
		return h.globeLayers.current, 0, nil
	case "getInterfaceMode":
		return h.pointer.mode, 0, nil
	case "selectHotKeyUnit":

		return 0, 0, recallNumberedUnit(p, int(index))
	case "setInterfaceMode":
		return 0, 0, h.setMode(p, index)
	case "getMousePos":
		point := h.pointer.motionSource.point98
		return int32(point[0]), int32(point[1]), nil
	case "getGotoPlot", "getMouseOverPlot":
		return h.plotCoordinates(p, name == "getMouseOverPlot")
	case "isOOSVisible":
		return int32(truth(h.score.oos)), 0, nil
	case "checkFlashUpdate":
		return int32(truth(h.score.poll(GameMilliseconds()))), 0, nil
	case "isFlashingPlayer", "shouldFlash", "checkFlashReset":
		if err := h.ensureFlash(p, index); err != nil {
			return 0, 0, err
		}
		stamp := h.score.stamps[index]
		switch name {
		case "shouldFlash":
			return int32(truth(h.score.phase(index, GameMilliseconds()))), 0, nil
		case "checkFlashReset":
			h.score.expire(index, GameMilliseconds())
			return 0, 0, nil
		}
		return int32(truth(stamp != 0)), 0, nil
	case "selectCity", "selectCityTestProduction", "addSelectedCity", "clearSelectedCities":
		return (citySelection{p, h}).query(name, selectedObject{index, extra})
	case "cachedVisibleAction":
		if index < 0 || int(index) >= len(h.actions.visible) {
			return 0, 0, fmt.Errorf("invalid action strip position %d", index)
		}
		id := h.actions.visible[index]
		ok, e := actionInvoke(p, C.int(id), 0, h.pointer.gotoPlot, true, true)
		return id, int32(truth(ok)), e
	case "canHandleAction":
		ok, e := actionInvoke(p, C.int(index), 0, h.pointer.gotoPlot, extra != 0, false)
		if ok {
			return 1, 0, e
		}
		return 0, 0, e
	case "countEntities":
		v, e := nativeSelection(p, h.group, C.X5_N_COUNT_TYPE, nil, C.int(index))
		if e != nil {
			return 0, 0, e
		}
		return int32(v.value), 0, Check(p)
	case "getPlotListOffset", "getNumVisibleUnits":
		v, e := h.plotMetrics(p, name == "getPlotListOffset")
		return v, 0, e
	case "cacheInterfacePlotUnits":
		return 0, 0, h.cachePlotUnits(p, index, extra)
	case "getNumCachedInterfacePlotUnits":
		return int32(len(h.cachedPlotUnits)), 0, nil
	case "getCachedInterfacePlotUnit":
		if index < 0 || int(index) >= len(h.cachedPlotUnits) {
			return -1, -1, nil
		}
		unit := h.cachedPlotUnits[index]
		return unit.owner, unit.id, nil
	case "getPlotListColumn":
		return h.plotColumn, 0, nil
	}
	if field, ok := playerStatistics[name]; ok {
		if err := h.requirePostMenu(); err != nil {
			return 0, 0, err
		}
		var value C.int32_t
		var fail C.x5_failure
		if C.x5_player_stat_v1(p.Handle, p.Base, C.int32_t(field), C.int32_t(index), C.int32_t(extra), &value, &fail) == 0 {
			return 0, 0, errors.New(C.GoString(&fail.text[0]))
		}
		return int32(value), 0, Check(p)
	}
	op, ok := hudQueries[name]
	if !ok {
		return 0, 0, fmt.Errorf("unknown HUD query %q", name)
	}
	switch op {
	case C.X5_HUDQ_RETURN, C.X5_HUDQ_WAIT_OTHERS, C.X5_HUDQ_END, C.X5_HUDQ_WAIT_YOU:
		if h.hasOpenForm() {
			return 0, 0, nil
		}
		if (op == C.X5_HUDQ_END && !h.endTurnMessage) || (op == C.X5_HUDQ_WAIT_YOU && h.endTurnMessage) {
			return 0, 0, nil
		}
	case C.X5_HUDQ_END_STATE:
		if h.endTurnMessage {
			op = C.X5_HUDQ_HIGHLIGHT
		}
	}
	var value C.int32_t
	var fail C.x5_failure
	if C.x5_hud_sdk_query(p.Handle, p.Base, C.int(op), C.int32_t(index), &value, &fail) == 0 {
		return 0, 0, errors.New(C.GoString(&fail.text[0]))
	}
	if op == C.X5_HUDQ_PREPARE_ACTIONS {
		return int32(len(h.actions.visible)), 0, Check(p)
	}
	return int32(value), 0, Check(p)
}
