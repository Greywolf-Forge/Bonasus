//go:build bts319 && linux && amd64 && cgo

package session

/*
#cgo CXXFLAGS: -std=c++17 -O1 -g0 -Wno-template-body
#include "bridge.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"runtime"
	"runtime/cgo"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/presentationdiag"
	"bonasusx5/internal/terrain"
)

type Result struct {
	retainedCRT    *applicationCRTProcess
	Updates        uint64
	InitialTurn    int
	Opened, Closed bool
	Terminals      RuntimeTerminals
}

type services struct {
	campaignCache            string
	idleUnitQuery            *unitQueryScratch
	presentationDiagnostics  *presentationdiag.Journal
	shipRows                 []spaceShipRow
	shipActors               map[uint64]*shipScene
	worldLaunch              *worldLaunchModel
	launchGeneration         uint64
	viewport                 *presentation.ViewExchange
	cityLayoutRelief         *terrain.Relief
	cityLayoutReliefRevision uint64
	cityLayoutDetail         *lsystem.CityDetails
	cityWallOutline          *lsystem.CityWallOutline
	genericCityDirectory     string
	graphicsCRT              graphicscrt.Stream
	plotGraphicsProcess      *plotGraphicsProcessFields
	graphicsAssets           *nap.CurrentAssets
	graphicsAssetsAttempted  bool
	graphicsAssetsFailure    error
	graphicsLightsAttempted  bool
	graphicsLightsFailure    error
	applicationRuntime       *applicationRuntimeTerminal
	applicationCRT           *applicationCRTProcess
	runtimeTerminals         RuntimeTerminals
	pythonLifetime           pythonRuntimeLifetime
	privateScenes            *privateSceneRegistry
	privateLeaderProcess     *privateLeaderheadProcess
	privateShaderInputs      *currentNamedShaderInputs
	graphicsBinding          *graphicsResidencyBinding
	sourceFileSystem         *nap.CurrentSourceFileSystem
	graphicsLights           *graphicsLighting
	globeRenderer            *nap.CurrentGlobe
	globePending             *globeConstruction
	mainCamera               *presentation.OrdinaryZoom
	mainCameraPending        *presentation.OrdinaryZoom
	mainCameraTree           *nap.CurrentTree
	mainCameraViews          engineCameraBank
	mainCameraFailure        error
	mainCameraPixels         func() (int32, int32, error)
	particleProcess          *presentation.ParticleProcess
	cityLibrary              cityLSystemLibrary
	cityBillboards           []*cityBillboardRuntime
	pointer                  pointerState
	plots                    plotScene
	fileRequests             []FileRequest
	popupForms
	diploScreen     *DiplomacyScreen
	victoryReport   *VictoryReport
	hud             hudState
	actions         actionCatalog
	usedButtonPopup bool
	usedWidgetData  bool
	mappedClient    bool
	finderState
	transport localTransport
	signs     mapSignState
	engineState
	modem            *bool
	appInitialized   bool
	loadingInterface bool
	python           *pythonHost
	cold             *restoredState
	layoutInspected  bool
	mapAllocated     bool
	generator        unsafe.Pointer
	progress         *Progress
	audioService
	animationAssociations *animationAssociations
	visualMissions        visualMissionOwner
	entities              entityRegistry
	render                worldRenderState
	shuttingDown          bool
	done                  bool
	returnMenu            *string
	playerHost
	interfaceBits map[int32]bool
	textService
	infoWitness                                          string
	preMenu                                              bool
	postMenu, coresPrepared, gameConfigured, gameStarted bool
	mapScript                                            *selectedMap
	worldSetupRandom                                     *setupRandom
	xmlService
	tid    int
	opened bool
	closed bool
}

//export x5_host_globals
func x5_host_globals(handle C.uintptr_t, opening C.int) C.int {
	h := cgo.Handle(handle).Value().(*services)
	if platform.ThreadID() != h.tid || h.closed {
		return 0
	}
	if opening != 0 {
		if h.opened {
			return 0
		}
		h.opened = true
	} else {
		if !h.opened {
			return 0
		}
		h.closed = true
	}
	return 1
}

var inUse atomic.Bool

func WithGlobals(path string, use func(gamecore.Provider) error) (result Result, err error) {
	return withGlobals(path, nil, use)
}
func withGlobals(path string, host *services, use func(gamecore.Provider) error) (Result, error) {
	return runGlobals(path, host, gamecore.WithProvider, use)
}

type openGlobalsProvider = gamecore.ProviderOpener

func runGlobals(path string, host *services, open openGlobalsProvider, use func(gamecore.Provider) error) (result Result, err error) {
	if !inUse.CompareAndSwap(false, true) {
		return result, errors.New("SDK globals already in use")
	}
	defer inUse.Store(false)
	if host != nil {
		if host.applicationCRT != nil {

			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			result.retainedCRT = host.applicationCRT
			if !host.applicationCRT.attachAttempted {

				host.runtimeTerminals = RuntimeTerminals{Python: gamecore.TerminalNotStarted, SDK: gamecore.TerminalNotStarted}
			}
			if err := host.applicationCRT.attach(); err != nil {
				result.Terminals = host.runtimeTerminals
				return result, err
			}
			host.runtimeTerminals.SDK = gamecore.TerminalUnknown
		} else {
			host.runtimeTerminals = RuntimeTerminals{}
		}
	}
	var providerEvidence gamecore.ProviderEvidence
	providerEvidence, err = open(path, func(p gamecore.Provider) (useErr error) {
		if host == nil {
			host = &services{}
		}

		if !host.unitFrame.initialized {
			host.unitFrame = newUnitFrameState()
			host.pointer.motionSource.constructEngine()
		}

		retireDetail := true
		defer func() {
			if retireDetail {
				host.unitFrame.detailManager.retire()
			}
		}()
		if host.privateLeaderProcess == nil {
			host.privateLeaderProcess = &privateLeaderheadProcess{leader: -1}
		}
		if host.particleProcess == nil {
			host.graphicsCRT.Seed(1)
			host.particleProcess = presentation.NewParticleProcess(&host.graphicsCRT)
		}
		if host.plotGraphicsProcess == nil {
			host.plotGraphicsProcess = newPlotGraphicsProcessFields()
		}

		defer func() {
			if host.err != nil && !errors.Is(useErr, host.err) {
				useErr = errors.Join(useErr, host.err)
			}
		}()
		if host.progress == nil {
			host.progress = new(Progress)
		}
		startUpdates := host.progress.Updates()
		defer func() { result.Updates = host.progress.Updates() - startUpdates }()
		host.tid = platform.ThreadID()
		handle := cgo.NewHandle(host)
		defer handle.Delete()
		selectionClientOwned := false
		var detachGlobals func()
		defer func() {

			if !selectionClientOwned {
				useErr = errors.Join(useErr, host.closeUnpublishedSelection(p))
			}
			if detachGlobals != nil {
				detachGlobals()
			}
		}()
		var h *C.x5_globals
		var fail C.x5_failure
		bind := func(root, cache *C.char) error {
			h = C.x5_globals_bind_v1(p.Handle, p.Base, C.uintptr_t(handle), root, cache, &fail)
			if h == nil {
				return fmt.Errorf("bind globals: %s", C.GoString(&fail.text[0]))
			}
			detachGlobals = func() { C.x5_globals_detach_v1(h) }
			return nil
		}

		if host.campaignCache != "" {

			if host.catalog == nil || host.catalog.ModAssetsDirectory() == "" {
				return errors.New("campaign provider requires a mounted mod Assets directory")
			}
			root, cache := C.CString(host.catalog.ModAssetsDirectory()), C.CString(host.campaignCache)
			defer C.free(unsafe.Pointer(root))
			defer C.free(unsafe.Pointer(cache))
			if err := bind(root, cache); err != nil {
				return err
			}
		}
		if err := host.constructSelection(p); err != nil {
			return err
		}
		if err := host.constructContacts(p); err != nil {
			return err
		}

		if err := host.pointer.entityHover.InitializeConstructor(); err != nil {
			return err
		}
		host.pointer.motionSource.resetInterface()
		host.pointer.leftOrder = false
		host.storedVisibility = InterfaceHideAll
		if h == nil {
			if err := bind(nil, nil); err != nil {
				return err
			}
		}

		globalsInitialized := false
		defer func() {
			if !globalsInitialized && len(host.visualMissions.entries) != 0 {
				useErr = errors.Join(useErr, host.visualMissions.clear(false))
			}
		}()
		if C.x5_globals_init_v1(h, &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		globalsInitialized = true
		defer func() {
			defer activeClient.Store(nil)

			useErr = errors.Join(useErr, host.clearSavedStatistics(p))
			if selectionClientOwned {
				useErr = errors.Join(useErr, host.closeSelection(p))
			}
			useErr = errors.Join(useErr, host.closePopupDispatcher(p))

			var privateSceneTerminalErr error
			if host.privateScenes != nil {
				privateSceneTerminalErr = ClosePrivateScenes(p)
			}
			privateSceneTerminalErr = errors.Join(privateSceneTerminalErr, host.closeShipActors())
			useErr = errors.Join(useErr, privateSceneTerminalErr)
			host.shuttingDown = true
			host.done = true
			_, transportErr := host.transport.consume(p, false)
			useErr = errors.Join(useErr, transportErr)

			var fontTerminalErr error
			if privateSceneTerminalErr == nil {
				fontTerminalErr = host.closeApplicationRuntime(p)
				host.applicationCRT.fontTerminal(fontTerminalErr)
			} else if host.applicationCRT != nil {

				host.applicationCRT.fonts = gamecore.TerminalUnknown
			}
			useErr = errors.Join(useErr, fontTerminalErr)

			retireDetail = false
			C.x5_globals_uninit_v1(h)
			signTerminalErr := host.signs.retire()
			host.applicationCRT.signTerminal(signTerminalErr)
			terminalErr := func() error {

				if err := errors.Join(privateSceneTerminalErr, fontTerminalErr, signTerminalErr); err != nil {
					return err
				}
				if err := host.closeGenerator(p); err != nil {
					return err
				}
				if err := host.entities.finish(); err != nil {
					return err
				}
				if err := host.finishPlots(); err != nil {
					return err
				}
				if err := host.stopGraphics(p); err != nil {
					return err
				}

				if err := host.visualMissions.clear(false); err != nil {
					return err
				}
				host.retireCurrentNamedShaderInputs()
				retireDetail = true
				return nil
			}()
			useErr = errors.Join(useErr, terminalErr)

			useErr = errors.Join(useErr, host.closeArt(p))
			var witness *C.char
			if host.infoWitness != "" {
				witness = C.CString(host.infoWitness)
				defer C.free(unsafe.Pointer(witness))
			}
			C.x5_globals_clear_info_v1(h, witness)
			useErr = errors.Join(useErr, host.closePreMenu(p))
			result.Closed = host.closed
		}()
		result.Opened = host.opened
		if !result.Opened {
			return errors.New("GC.init completed without EXE globals")
		}
		var turn C.int32_t
		if C.x5_globals_turn_v1(h, &turn, &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		result.InitialTurn = int(turn)
		if use != nil {
			activeClient.Store(&sessionClient{provider: p, host: host, token: uintptr(handle)})

			if err := host.adoptSelection(p); err != nil {
				return err
			}
			selectionClientOwned = true
			return use(p)
		}
		return nil
	})

	result.Terminals.SDK = providerEvidence.Terminal
	if host != nil {
		host.runtimeTerminals.SDK = providerEvidence.Terminal
		result.Terminals = host.runtimeTerminals

		err = errors.Join(err, host.applicationCRT.retire(host.runtimeTerminals.Python, host.runtimeTerminals.SDK))
	}
	if result.Opened && !result.Closed {
		err = errors.Join(err, errors.New("GC.uninit completed without releasing EXE globals"))
	}
	return
}
