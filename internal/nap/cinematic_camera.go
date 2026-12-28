// SPDX-License-Identifier: MIT

package nap

import (
	"errors"
	"fmt"
	"math"
)

type NIFLookAt struct {
	Flags      uint16
	TargetName string
}

type CinematicCamera struct {
	Camera, Rig, Aim int32
	Start, Stop      float32
	Position         KFTrack
	AimAt            NIFVec3
	Child            NIFTransformRaw
	Lens             NIFCameraLens
}

func cameraRig(w NIFRecordWalk, graph []sceneObject) (*CinematicCamera, error) {
	if len(w.Roots) != 2 || w.Roots[0].Value < 0 || w.Roots[1].Value < 0 {
		return nil, errors.New("scene and camera footer roots are required")
	}
	root, cam := w.Roots[0].Value, w.Roots[1].Value
	rs := w.Records
	if rs[root].Type != "NiNode" || rs[cam].Camera == nil || rs[cam].Camera.Orthographic || recordLink(rs[cam], "controller") >= 0 {
		return nil, errors.New("unavailable cinematic camera root or projection")
	}
	rig := int32(graph[cam].parent)
	if rig < 0 || rs[rig].Type != "NiNode" {
		return nil, errors.New("camera lacks its original rig occurrence")
	}
	linked := func(i int32, typ string) *NIFRecordRange {
		if i < 0 || int(i) >= len(rs) || rs[i].Type != typ {
			return nil
		}
		return &rs[i]
	}
	active := linked(recordLink(rs[rig], "controller"), "NiTransformController")
	if active == nil || active.Clock == nil {
		return nil, errors.New("camera rig has no transform controller")
	}
	c := active.Clock
	if c.Next != -1 || c.Target != rig || c.Flags != 0x8c || c.Phase != 0 || c.Frequency != 1 || !finite32(c.Start) || !finite32(c.Stop) || c.Stop <= c.Start {
		return nil, errors.New("unprojected cinematic transform controller timing")
	}
	look := linked(c.Interpolator, "NiLookAtInterpolator")
	if look == nil || look.LookAt == nil || look.LookAt.Flags != 4 || look.LookAt.TargetName != "" {
		return nil, errors.New("camera rig requires an alternate aim interpolator")
	}
	aim := linked(recordLink(*look, "look-at-node"), "NiNode")
	if aim == nil || aim.Local == nil {
		return nil, errors.New("camera aim is missing")
	}
	identity := NIFMatrix3Raw{1, 0, 0, 0, 1, 0, 0, 0, 1}
	for _, node := range []int{int(rig), int(aim.Index)} {
		reached := node == int(root)
		for i := graph[node].parent; i >= 0; i = graph[i].parent {
			a := rs[i]
			if recordLink(a, "controller") >= 0 || a.Local == nil || a.Local.Translation != (NIFVec3{}) || a.Local.Rotation != identity || a.Local.Scale != 1 {
				return nil, errors.New("moving cinematic parent frame")
			}
			reached = reached || i == int(root)
		}
		if !reached {
			return nil, errors.New("cinematic target outside the scene root")
		}
	}
	aimCtl := linked(recordLink(*aim, "controller"), "NiTransformController")
	if aimCtl == nil || aimCtl.Clock == nil || aimCtl.Clock.Target != int32(aim.Index) || aimCtl.Clock.Next != -1 || aimCtl.Clock.Flags != 0x8c || aimCtl.Clock.Start != aimCtl.Clock.Stop {
		return nil, errors.New("moving camera aim controller")
	}
	ip := linked(aimCtl.Clock.Interpolator, "NiTransformInterpolator")
	if ip == nil || ip.TransformInterpolator == nil {
		return nil, errors.New("missing cinematic target interpolator")
	}
	at := ip.TransformInterpolator
	delta := linked(at.Data, "NiTransformData")
	if delta == nil || delta.TransformData == nil || len(delta.TransformData.Translation.Keys) != 0 {
		return nil, errors.New("moving camera aim translation")
	}
	for _, v := range at.Pose.Translation {
		if math.Float32bits(v) != 0xff7fffff {
			return nil, errors.New("posed camera aim needs evaluation")
		}
	}
	for _, x := range []struct {
		k     string
		value float32
	}{{"look-at-roll", 0}, {"look-at-scale", 1}} {
		b := linked(recordLink(*look, x.k), "NiFloatInterpolator")
		if b == nil || b.FloatInterpolator == nil || b.FloatInterpolator.Data != -1 || b.FloatInterpolator.Scalar != x.value {
			return nil, fmt.Errorf("unprojected camera %s", x.k)
		}
	}
	pos := linked(recordLink(*look, "look-at-translation"), "NiPoint3Interpolator")
	if pos == nil {
		return nil, errors.New("cinematic translation link missing")
	}
	data := linked(recordLink(*pos, "point3-data"), "NiPosData")
	if data == nil || data.Position == nil {
		return nil, errors.New("cinematic translation key source missing")
	}
	t := data.Position
	if t.Mode != 1 || len(t.Keys) == 0 || t.Keys[0].Time != c.Start || t.Keys[len(t.Keys)-1].Time != c.Stop {
		return nil, errors.New("cinematic keys do not cover the direct controller")
	}
	if e := validateTrack(*t); e != nil {
		return nil, e
	}
	return &CinematicCamera{Camera: cam, Rig: rig, Aim: int32(aim.Index), Start: c.Start, Stop: c.Stop, Position: *t, AimAt: aim.Local.Translation, Child: *rs[cam].Local, Lens: *rs[cam].Camera}, nil
}
