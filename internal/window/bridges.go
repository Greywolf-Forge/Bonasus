//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
)

type BridgeSceneReport struct {
	terrain.BridgeScene
	Models  []PlotModelReport
	Visible int
}

func (l *Land) drawBridges(world *terrain.Surface, source terrain.BridgeScene, mask presentation.RenderMask, fogChanged bool) error {
	u := l.units
	if len(source.Instances) > 0 {
		u.preparePlotModels()
	}
	report := &BridgeSceneReport{BridgeScene: source}
	l.report.Bridges = report
	if len(source.Instances) == 0 && u.bridgeCount == 0 {
		return nil
	}
	live := make(map[uint64]bool, len(source.Instances))
	s := scene{w: l.window}
	size := world.Fog().Size()
	visible := mask.Shows(presentation.RenderBridge)
	for _, v := range source.Instances {
		if v.PlotSize <= 0 {
			return errors.New("bridge without active plot size")
		}
		live[v.Serial] = true
		id := placedModelOwner{serial: v.Serial, bridge: true}
		n := u.plotOwners[id]
		if n == nil {
			n = &plotNodes{visible: true}
			n.parent = s.add(u.port, "Node3D")
			n.buildings = n.parent
			u.plotOwners[id] = n
		}
		if visible != n.visible {
			s.set(n.parent, "set_visible", visible)
			n.visible = visible
		}
		if visible {
			report.Visible++
		}
		k := 1 / v.PlotSize
		at := vec3{float32(size.X)*.5 + v.Point[0]*k, v.Point[2] * k, float32(size.Y)*.5 - v.Point[1]*k}
		if len(n.models) == 0 || n.point != v.Point || n.plotSize != v.PlotSize {
			s.set(n.parent, "set_position", at)
			s.set(n.parent, "set_scale", vec3{k, k, k})
			n.elevation, n.point, n.plotSize, n.rate = at.Y, v.Point, v.PlotSize, 1
		}
		if s.err != nil {
			return s.err
		}
		if len(n.models) == 0 {
			a := terrain.PlotAsset{NIF: v.Model, ArtScale: v.Scale, GlobalScale: 1, FacingDegrees: -float32(v.Direction*45 + 90)}
			m, e := l.plotModel(n, id, false, "", a)
			if e != nil {
				return e
			}
			n.models = []*plotModelFigure{m}
			if e := l.plotFog(m, world); e != nil {
				return e
			}
		} else {
			if e := l.plotFog(n.models[0], world); e != nil {
				return e
			}
		}
		report.Models = append(report.Models, n.models[0].details)
	}
	for id, n := range u.plotOwners {
		if id.bridge && !live[id.serial] {
			n.close(l.window)
			delete(u.plotOwners, id)
		}
	}
	u.bridgeCount = len(live)
	return s.err
}
