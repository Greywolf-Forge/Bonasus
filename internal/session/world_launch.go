//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "ship_actions.h"
*/
import "C"

import (
	"errors"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func CurrentWorldLaunch(p gamecore.Provider) (*presentation.WorldLaunch, error) {
	h, e := postMenuOwner(p)
	if e != nil || h.worldLaunch == nil {
		return nil, e
	}
	return h.launchSnapshot(), nil
}

func (h *services) launchSnapshot() *presentation.WorldLaunch {
	v := h.worldLaunch.WorldLaunch
	v.Tracks = slices.Clone(v.Tracks)
	return &v
}

//export x5_add_launch_v1
func x5_add_launch_v1(token C.uintptr_t, player C.int32_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if err := h.installLaunch(activeClient.Load().provider, int32(player)); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

type worldLaunchModel struct {
	presentation.WorldLaunch
	wrapper *presentation.CurrentAnimationWrapper
	root    nap.CurrentAVSlot
}

func (h *services) retireLaunch() error {
	old := h.worldLaunch
	if old == nil {
		return nil
	}
	if old.wrapper != nil {
		if err := old.wrapper.Destroy(); err != nil {
			return err
		}
		old.wrapper = nil
	}
	if err := old.root.Clear(); err != nil {
		return err
	}
	h.worldLaunch = nil
	return nil
}

func (h *services) installLaunch(p gamecore.Provider, player int32) error {
	var elapsed float32
	if h.worldLaunch != nil {
		elapsed = h.worldLaunch.Elapsed
	}
	if err := h.retireLaunch(); err != nil {
		return err
	}
	if h.launchGeneration == ^uint64(0) {
		return errors.New("launch generation overflow")
	}
	h.launchGeneration++
	out := &worldLaunchModel{WorldLaunch: presentation.WorldLaunch{Player: player, Generation: h.launchGeneration, Elapsed: elapsed}}
	h.worldLaunch = out
	if _, e := (SpaceShipSource{p}).rows(); e != nil {
		return e
	}
	out.File = h.shipRows[h.shipRowIndex(spaceShipKey{1, -1, -1, -1})].file
	if out.File == "" {
		return errors.New("world launch has no file")
	}
	origin, tracks, err := h.launchInventory(p, player, 14, 0)
	if err != nil {
		return err
	}
	out.Origin, out.Position, out.Tracks = origin, origin, tracks
	camera := h.shipRows[h.shipRowIndex(spaceShipKey{4, -1, -1, -1})]
	out.Node, out.Event = camera.node, camera.event
	out.Elapsed = 0
	return nil
}

func (h *services) launchInventory(p gamecore.Provider, player, smoke, priority int32) ([3]float32, []presentation.LaunchTrack, error) {
	var origin C.x5_launch_origin
	var fail C.x5_failure
	if C.x5_launch_read_v1(p.Handle, p.Base, C.int32_t(player), &origin, nil, 0, &fail) == 0 {
		return [3]float32{}, nil, errors.New(C.GoString(&fail.text[0]))
	}
	parts := make([]C.x5_launch_part, int(origin.count))
	if len(parts) > 0 {
		if C.x5_launch_read_v1(p.Handle, p.Base, C.int32_t(player), &origin, &parts[0], origin.count, &fail) == 0 {
			return [3]float32{}, nil, errors.New(C.GoString(&fail.text[0]))
		}
		if int(origin.count) != len(parts) {
			return [3]float32{}, nil, errors.New("launch project inventory changed")
		}
	}
	var tracks []presentation.LaunchTrack

	for _, group := range []struct{ kind, priority int32 }{{7, 1}, {11, 100}, {smoke, priority}} {
		for _, r := range h.shipRows {
			if r.key.kind == group.kind {
				tracks = append(tracks, presentation.LaunchTrack{Event: r.event, Priority: group.priority, Project: -1, Part: -1, Art: -1})
			}
		}
	}
	for _, part := range parts {
		if part.art < 0 {
			continue
		}
		id, n, art := int32(part.project), int32(part.part), int32(part.art)
		event := h.shipEvent(10, id, n, art)
		tracks = append(tracks, presentation.LaunchTrack{Event: event, Priority: n + 2, Project: id, Part: n, Art: art})
	}
	return [3]float32{float32(origin.x), float32(origin.y), 0}, tracks, nil
}

func (h *services) advanceWorldLaunch(p gamecore.Provider, frame presentation.UnitFrame) (*presentation.WorldLaunch, error) {
	if h.worldLaunch == nil {
		return nil, nil
	}
	focused, e := InterfaceFocused(p)
	if e != nil {
		return nil, e
	}
	if e = h.updateLaunchPosition(frame.Delta, focused); e != nil || h.worldLaunch == nil {
		return nil, e
	}
	if focused {
		return h.launchSnapshot(), nil
	}
	network, e := frameNetwork(p)
	if e != nil {
		return nil, e
	}
	if !network && h.worldLaunch.Elapsed < 1 {
		if h.mainCamera != nil || h.mainCameraPending != nil || h.mainCameraFailure != nil {

			if err := h.selectMainCameraTarget(p, h.worldLaunch.Position, presentation.CameraLookNormal, nil); err != nil {
				return nil, err
			}
		} else {
			maximum, e := detailFloat(p, "CAMERA_MAX_TRAVEL_DISTANCE")
			if e != nil {
				return nil, e
			}
			h.publishCamera(&CameraTarget{LookType: presentation.CameraLookNormal, LookTypeKnown: true, Active: true, Point: h.worldLaunch.Position, PlotSize: frame.PlotSize, MaxTravel: maximum})
		}
		if h.err != nil {
			return nil, h.err
		}
	}
	return h.launchSnapshot(), nil
}

func (h *services) updateLaunchPosition(delta float32, focused bool) error {
	if focused {
		return nil
	}
	v := h.worldLaunch
	t := pc24.Add(float64(v.Elapsed), float64(delta))
	v.Elapsed = float32(t)
	if t > 60 {
		return h.retireLaunch()
	}
	return v.place(float32(pc24.Mul(pc24.Mul(t, t), 20)))
}

func (v *worldLaunchModel) place(z float32) error {
	ref := v.root.Borrow()
	if ref.IsNull() {
		v.Position[2] = z
		return nil
	}
	tree, root, e := ref.Resolve()
	if e != nil {
		return e
	}
	local, e := tree.Local(root)
	if e != nil {
		return e
	}
	local.Translation[2] = z
	if e = tree.SetLocal(root, local); e != nil {
		return e
	}
	v.Position = local.Translation
	return nil
}
