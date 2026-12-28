//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "camera.h"
#include "city_selection.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"math"
	"unsafe"
)

type CityCameraRequest struct {
	Entity                      uint64
	Owner, City, Building, Mode int
	Distance                    float32
	Pending                     string
}

type CityViewSettings struct {
	Distance, Turn float32
	NoPitch        bool
}
type CameraTarget struct {
	Pending             []*CameraTarget `json:"-"`
	Incarnation         uint32
	SourceSerial        uint64
	LookType            int32
	LookTypeKnown       bool
	SelectionDirty      bool                     `json:",omitempty"`
	ReleaseLocked       bool                     `json:",omitempty"`
	BattleZoom          *presentation.BattleZoom `json:",omitempty"`
	BattleDirection     *[3]float32              `json:",omitempty"`
	CityView            *CityViewSettings        `json:",omitempty"`
	City                *CityCameraRequest       `json:",omitempty"`
	Serial              uint64
	Active              bool
	PlotX, PlotY        int
	Point               [3]float32
	PlotSize, MaxTravel float32
}

func BindViewport(p gamecore.Provider, v *presentation.ViewExchange) error {
	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.viewport = v
	return nil
}

func (h *services) mainCameraStarted() bool {
	return h.mainCamera != nil || h.mainCameraPending != nil || h.mainCameraFailure != nil
}

func (h *services) hasCameraClient() bool {
	return h.mappedClient || h.viewport != nil || h.landscape != nil ||
		h.windowLandscapeUnavailable != "" || h.mainCameraStarted()
}

//export x5_current_camera_xy
func x5_current_camera_xy(token C.uintptr_t, x, y *C.float) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}

	if h.mainCamera == nil && !h.mappedClient {
		return 0
	}
	target, err := h.mainCamera.MainCameraCurrentTarget()
	if err != nil {
		h.fail(err)
		return -1
	}
	*x, *y = C.float(target[0]), C.float(target[1])
	return 1
}

//export x5_camera_battle_target
func x5_camera_battle_target(token C.uintptr_t, x, y C.int, px, py, pz, scale, maximum C.float, borrowedDirection unsafe.Pointer, zoom C.int) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	point := [3]float32{float32(px), float32(py), float32(pz)}
	kind := int32(presentation.CameraLookBattle)
	if zoom != 0 {
		kind = presentation.CameraLookBattleZoom
	}

	readDirection := func() ([3]float32, error) {
		return readBattleCameraDirection(borrowedDirection)
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		h.fail(errors.New("battle camera has no active SDK session"))
		return
	}
	if h.mainCameraStarted() {
		if err := h.selectMainCameraTarget(client.provider, point, kind, readDirection); err != nil {
			h.fail(err)
		}
		return
	}
	direction, err := readDirection()
	if err != nil {
		h.fail(err)
		return
	}
	v := &CameraTarget{LookType: kind, LookTypeKnown: true, Active: true, PlotX: int(x), PlotY: int(y), Point: point, PlotSize: float32(scale), MaxTravel: float32(maximum), BattleDirection: &direction}
	if err := h.publishBattleTarget(client.provider, v); err != nil {
		h.fail(err)
	}
}

func (h *services) publishBattleTarget(p gamecore.Provider, v *CameraTarget) error {
	if !h.hasCameraClient() {
		return nil
	}
	if v.LookType == presentation.CameraLookBattleZoom {
		view, err := h.battleZoomView(p, v.Point)
		if err != nil {
			return err
		}
		v.BattleZoom = view
	}
	h.publishCamera(v)
	return nil
}

//export x5_release_battle_camera
func x5_release_battle_camera(token C.uintptr_t) {
	if h := mapOwner(token); h != nil {
		h.releaseBattleCamera()
	}
}

func (h *services) releaseBattleCamera() {
	if h.hasCameraClient() {

		h.restoreCameraRequest(&CameraTarget{ReleaseLocked: true})
	}
}

func (h *services) restoreCameraRequest(v *CameraTarget) {
	if h.mainCamera == nil {
		if h.mainCameraPending != nil || h.mainCameraFailure != nil {
			h.fail(&nap.UnsupportedCurrent{Operation: "camera restore was interrupted"})
			return
		}
		h.publishCamera(v)
		return
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		h.fail(errors.New("Main restore has no current SDK session owner"))
		return
	}
	if err := h.checkDetailOwner(client.provider); err != nil {
		h.fail(err)
		return
	}

	if prior := h.camera; prior != nil && prior.Incarnation == h.render.epoch {
		frontier := uint64(0)
		if h.unitFrame.cameraRequestIncarnation == prior.Incarnation {
			frontier = h.unitFrame.cameraRequestFrontier
		}
		if prior.SourceSerial > frontier {
			h.fail(&nap.UnsupportedCurrent{Operation: "camera restore must wait for pending target updates"})
			return
		}
	}
	if err := h.mainCamera.RestoreMainCamera(h.mainCameraStartupCalls(client.provider)); err != nil {
		h.fail(err)
	}

}

func (h *services) publishCamera(v *CameraTarget) {
	v.Serial = 1
	if h.camera != nil {
		if h.camera.Serial == math.MaxUint64 {
			h.fail(errors.New("camera publication serial overflow"))
			return
		}
		v.Serial = h.camera.Serial + 1
	}
	v.Incarnation = h.render.epoch
	var pending []*CameraTarget
	if prior := h.camera; prior != nil && prior.Incarnation == v.Incarnation {
		v.SourceSerial = prior.SourceSerial
		frontier := uint64(0)
		if h.unitFrame.cameraRequestIncarnation == v.Incarnation {
			frontier = h.unitFrame.cameraRequestFrontier
		}
		for _, call := range prior.Pending {
			if call.SourceSerial > frontier {
				pending = append(pending, call)
			}
		}
	}
	if v.City == nil {
		if v.SourceSerial == math.MaxUint64 {
			h.fail(errors.New("camera source request serial overflow"))
			return
		}
		v.SourceSerial++
		call := *v
		call.Pending = nil
		pending = append(pending, &call)
	}
	v.Pending = pending
	if v.Active {
		h.cameraLooked = true
	}
	h.camera = v
	if traceMapPointCamera {
		traceCameraSource(v)
	}
}

//export x5_camera_target
func x5_camera_target(token C.uintptr_t, active, lookType, selection, x, y C.int, px, py, pz, scale, maximum C.float) {
	h := mapOwner(token)
	if h == nil {
		return
	}

	v := &CameraTarget{LookType: int32(lookType), LookTypeKnown: active != 0, Active: active != 0, PlotX: int(x), PlotY: int(y), Point: [3]float32{float32(px), float32(py), float32(pz)}, PlotSize: float32(scale), MaxTravel: float32(maximum)}
	if !v.Active {
		h.restoreCameraRequest(v)
		return
	}
	if h.mainCameraStarted() {
		client := activeClient.Load()
		if client == nil || client.host != h {
			h.fail(errors.New("camera target has no active SDK session"))
			return
		}
		if selection != 0 {
			point, err := h.nearestCameraImage(v.Point)
			if err != nil {
				h.fail(err)
				return
			}
			v.Point = point
		}
		if err := h.selectMainCameraTarget(client.provider, v.Point, v.LookType, nil); err != nil {
			h.fail(err)
		}
		return
	}
	if h.landscape != nil {

		var e error
		if selection != 0 {
			v.Point, e = h.nearestCameraImage(v.Point)
			if e != nil {
				h.fail(e)
				return
			}
		}
		z, e := h.landscape.HeightAt(v.Point, true)
		if e != nil {
			h.fail(e)
			return
		}
		if int32(lookType) != presentation.CameraLookCity {
			z += 30
		}
		if math.IsNaN(float64(z)) || math.IsInf(float64(z), 0) {
			h.fail(errors.New("camera target height is not finite"))
			return
		}
		v.Point[2] = z
	}
	if int32(lookType) == presentation.CameraLookCity && v.Active {
		p := activeClient.Load().provider
		var source C.x5_camera_city_settings
		var f C.x5_failure
		rc := C.x5_camera_city_settings_v1(p.Handle, p.Base, &source, &f)
		if e := nativePointerResult(p, rc, &f); e != nil {
			h.fail(e)
			return
		}
		v.CityView = &CityViewSettings{Distance: float32(source.distance), Turn: float32(source.turn), NoPitch: source.no_pitch != 0}
	}
	h.publishCamera(v)
}

func AdvanceSelectionQuarter(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil || !h.plots.live {
		return e
	}
	var admitted C.int
	var f C.x5_failure
	if C.x5_selection_cycle_v1(p.Handle, p.Base, &admitted, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if e = Check(p); e != nil || admitted == 0 || !h.interfaceBits[0] {
		return e
	}
	return h.applySelectionCamera(p)
}

func (h *services) applySelectionCamera(p gamecore.Provider) error {
	var f C.x5_failure
	before := h.camera
	if C.x5_selection_camera_dirty_v1(p.Handle, p.Base, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	if h.camera != before {
		next := *h.camera
		next.SelectionDirty = true
		h.camera = &next
	}
	return nil
}

func CurrentCamera(p gamecore.Provider) (*CameraTarget, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if h.camera != nil && h.camera.Incarnation != h.render.epoch {
		return nil, nil
	}
	return h.camera, nil
}

func (h *services) nearestCameraImage(point [3]float32) ([3]float32, error) {
	if control := h.mainCamera; control != nil {
		return control.NearestMainCameraPoint(point, func(point [3]float32, readCurrent func() ([3]float32, error)) ([3]float32, error) {

			relief, ok := h.landscape.(*terrain.Relief)
			if !ok {
				return point, &nap.UnsupportedCurrent{Operation: "nearest image has no terrain"}
			}
			return relief.CameraNearestPointWithQueries(point, func() ([3]float32, error) {
				if h.mainCamera != control {
					return [3]float32{}, errors.New("nearest image lost its active camera")
				}
				return readCurrent()
			}, func(axis int) (bool, error) {
				client := activeClient.Load()
				if client == nil || client.host != h {
					return false, errors.New("wrapping requires an active SDK session")
				}
				return h.currentMapWrap(client.provider, axis)
			})
		})
	}
	if h.mainCameraPending != nil || h.mainCameraFailure != nil {
		return point, &nap.UnsupportedCurrent{Operation: "nearest image camera operation was interrupted"}
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if v, ready := h.viewport.Read(); ok && h.cameraLooked && ready && v.HasTarget {
		return relief.NearestImage(point, [3]float32{v.TargetXY[0], v.TargetXY[1], 0})
	}
	return point, nil
}

func LookAtMinimap(p gamecore.Provider, source gfc.Minimap, event gfc.MinimapPointer) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok || relief.PlotGrid() != source.Grid() {
		return errors.New("minimap camera requires its active landscape")
	}
	b := source.Bounds
	xy, ok := event.Section.PointerXY(event.Local, [2]float32{b[1] - b[0], b[3] - b[2]}, source.Grid(), relief.PlotSize())
	if !ok {
		return nil
	}
	point := [3]float32{xy[0], xy[1], relief.WaterElevation()}
	point, err = h.nearestCameraImage(point)
	if err != nil {
		return err
	}
	var failure C.x5_failure
	if C.x5_minimap_look_at(C.uintptr_t(activeClient.Load().token), p.Handle, p.Base, C.float(point[0]), C.float(point[1]), C.float(point[2]), truth(event.Drag), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return Check(p)
}
