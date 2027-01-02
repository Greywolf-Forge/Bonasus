//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gamecore"
)

func ReturnToMenu(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if h.done || h.shuttingDown || !h.appInitialized || h.mapScript != nil || h.loadingInterface ||
		(!h.gameStarted && !h.coldUpdateReady()) {
		return errors.New("menu reset requires an unwound, live single-player game")
	}
	if h.transport.inputBatch || h.transport.draining {
		return errors.New("menu reset during message dispatch")
	}
	if h.entities.unitPresentation != nil || h.entities.cityTimeFeed != nil {
		return errors.New("menu reset requires detached world presentation consumers")
	}
	if err := h.endWorldInterface(p); err != nil {
		return err
	}
	if err = h.closeGenerator(p); err != nil {
		return err
	}
	if h.plots.live {
		if err = setSDKGraphicsInitialized(p, false); err != nil {
			return err
		}
		h.plots.live = false
	}
	if err = resetSDKWorld(p); err != nil {
		return err
	}
	if len(h.paths) != 0 {
		return errors.New("map search trees survived SDK reset")
	}
	h.cold = nil

	if err = h.signs.retire(); err != nil {
		return err
	}
	if n := len(h.entities.byHolder); n != 0 {
		return fmt.Errorf("SDK menu reset left %d live native entities", n)
	}
	if err = h.entities.finish(); err != nil {
		return err
	}
	if err = h.finishPlots(); err != nil {
		return err
	}
	if err = h.releaseWorldGraphics(p); err != nil {
		return err
	}
	if hovered, e := h.currentHoveredEntity(); e != nil {
		return e
	} else if hovered.alternatives() != 0 {
		return errors.New("retired world left an entity under the pointer")
	}
	if err = h.visualMissions.clear(false); err != nil {
		return err
	}
	if h.output != nil {
		if err = h.output.EndWorld(); err != nil {
			return err
		}
	}
	music := &h.soundtrack
	*music = soundtrackState{profile: music.profile, muted: music.muted, custom: music.custom}
	h.worldAudio = worldAudioState{}

	h.entities.unitConstructed = false
	h.transport = localTransport{}

	h.plots = plotScene{serial: h.plots.serial, renderQuality: h.plots.renderQuality}
	h.landscape, h.cityLayoutRelief = nil, nil
	h.windowLandscapeUnavailable = ""
	h.walls, h.lines = wallState{}, strategyLines{}
	h.globeLayers = nil
	h.globeReturnZoom, h.globeToggleRequested = 0, false
	h.indicatorLayout.base, h.indicatorLayout.sized = nil, nil
	h.victoryReport, h.fileRequests, h.openSlots = nil, nil, nil
	h.hud = hudState{}
	clear(h.dirtyEngine)
	h.camera, h.ordinaryLens, h.keyProjection = nil, nil, nil
	h.cameraLooked = false
	h.turns.latest.Store(nil)
	h.gameConfigured, h.gameStarted, h.playersStarted = false, false, false
	h.layoutInspected, h.mapAllocated = false, false
	h.worldSetupRandom = nil
	h.returnMenu = nil
	return SetApplicationMenu(p, true)
}

func (h *services) endWorldInterface(p gamecore.Provider) error {
	if h.changing || h.helpRead || h.pointer.mouseCallback || h.pointer.entityQueryPending != nil ||
		h.pointer.eventHover != nil || h.pointer.reporting || h.hud.log != nil || h.diploScreen != nil ||
		h.saving || h.writingReplay {
		return errors.New("menu reset during an active interface operation")
	}
	if h.globeLayers != nil {
		if err := h.selectMapLayer(p, -1, false); err != nil {
			return err
		}
	}
	if h.endWorldScreens != nil {

		if err := (citySelection{p, h}).clear(); err != nil {
			return err
		}
		if err := h.clearSelectionUnits(p, false); err != nil {
			return err
		}
		if err := h.endWorldScreens(); err != nil {
			return err
		}
	}
	if _, err := h.transport.consume(p, false); err != nil {
		return err
	}
	if err := h.closeForms(p); err != nil {
		return err
	}

	if err := h.clearTriggeredEffects(); err != nil {
		return fmt.Errorf("retire live world effects: %w", err)
	}
	h.selectedCities.clear()
	h.pointer.flyout.close()
	if err := h.clearSelectionUnits(p, false); err != nil {
		return err
	}
	if err := h.setPointerPlot(p, &h.pointer.firstTurnPlot, nil); err != nil {
		return err
	}
	if err := h.setPointerPlot(p, &h.pointer.gotoPlot, nil); err != nil {
		return err
	}
	if err := SetSoundSelectionReady(p, false); err != nil {
		return err
	}
	return h.resetWorldInterface(p)
}

func (h *services) resetWorldInterface(p gamecore.Provider) error {
	h.resetInterfaceState()
	if err := h.resetSelectionGroup(p); err != nil {
		return err
	}
	clear(h.interfaceBits)
	return nil
}

func (h *services) resetInterfaceState() {
	h.pointer = pointerState{motionSource: h.pointer.motionSource, entityHover: h.pointer.entityHover}
	h.pointer.motionSource.resetInterface()
	if h.input != nil {
		h.input.hover.Store(nil)
		h.input.requestGroundFocus.Store(false)
	}
	h.originalPlot, h.lastSelected, h.cachedPlotUnits = nil, nil, nil
	h.plotColumn, h.originalIndex, h.plotButtons = 0, -1, 0
	h.plotLayoutReady = false
	h.cycleSelection, h.endTurnCounter, h.cityTab = 0, 0, 0
	h.endTurnMessage, h.hasMovedUnit = false, false
	h.cityScreen, h.testCityProduction = false, false
	h.showYields, h.bareMap, h.hud.force = false, false, false
	h.worldBuilder, h.advancedStart, h.builderMinimap = false, false, false
	h.storedVisibility = InterfaceHideAll
	h.helpSeen, h.helpTarget, h.retiredCityHelpFrame = helpObservation{}, helpTarget{}, nil
	clear(h.score.stamps)
	h.score = scoreState{stamps: h.score.stamps}
}
