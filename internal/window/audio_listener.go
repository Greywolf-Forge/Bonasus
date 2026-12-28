//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/audio"
	"bonasusx5/internal/presentation"
)

type worldAudioCamera interface {
	ObserveAmbience(presentation.AmbientView, bool)
}

func (l *Land) PublishAudioListener(output *audio.Output, ambient worldAudioCamera) {
	if l == nil || l.capture != nil {
		return
	}
	pose, present := l.currentAudioListenerPose()
	if ambient != nil {

		view, valid := l.ambientView(pose, present)
		ambient.ObserveAmbience(view, valid)
	}
	if output != nil && present {
		output.SetListener(pose)
	}
}

func (l *Land) ambientView(pose audio.ListenerPose, present bool) (presentation.AmbientView, bool) {
	if !present || !pose.FocusObserved || l.mapped == nil || l.mapped.frame == nil {
		return presentation.AmbientView{}, false
	}
	f := l.mapped.frame
	if !f.Current.Zoom.Known || !f.PhysicalMain && (l.battleOrigin != nil || l.ordinaryZoom == nil || l.scale != l.ordinaryZoom.Scale()) {
		return presentation.AmbientView{}, false
	}
	var cities *presentation.AmbientField
	if l.units != nil {
		cities = l.units.cityField
	}
	return presentation.AmbientView{Cities: cities, Focus: pose.Focus, PlotSize: pose.PlotSize, Rivers: l.riverField, Zoom: f.Current.Zoom.Value, Maximum: f.MaximumDistance}, true
}

func (l *Land) currentAudioListenerPose() (audio.ListenerPose, bool) {
	if l == nil || l.capture != nil || l.source == nil {
		return audio.ListenerPose{}, false
	}
	height, _ := l.source.LightingSource()
	if height == nil {
		return audio.ListenerPose{}, false
	}
	scale := height.PlotSize()
	p := l.MapProjection()
	eye := p.CameraEye(scale)
	forward, _, right := p.CameraAxes()
	var focus [3]float32
	focusObserved := l.mapped != nil && p.Perspective != nil
	if focusObserved {
		for axis, value := range p.Perspective.Target {
			focus[axis] = float32(value)
		}
	}
	return audio.ListenerPose{
		Focus: focus, FocusObserved: focusObserved,
		Eye:   eye,
		Right: right, Forward: forward,
		Width: l.report.Width, Height: l.report.Height, WrapX: l.report.WrapX, WrapY: l.report.WrapY, PlotSize: scale,
	}, true
}
