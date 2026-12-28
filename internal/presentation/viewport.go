package presentation

import (
	"sync"
	"sync/atomic"
)

type ViewExchange struct {
	current atomic.Pointer[ViewState]
	zoomMu  sync.Mutex
	zoom    []float32
}

func (v *ViewExchange) RequestZoom(value float32) {
	v.zoomMu.Lock()
	defer v.zoomMu.Unlock()
	v.zoom = append(v.zoom, value)
}

func (v *ViewExchange) TakeZoomRequests() []float32 {
	v.zoomMu.Lock()
	defer v.zoomMu.Unlock()
	q := v.zoom
	v.zoom = nil
	return q
}

type GlobePhase uint8

const (
	GlobeNear GlobePhase = iota
	GlobeTransition
	GlobeFar
)

type Projection uint8

const (
	ProjectionUnavailable Projection = iota
	ProjectionMap
	ProjectionGlobe
)

type ViewState struct {
	Look                      CameraLookCurrent
	Projection                Projection
	GlobePhase                GlobePhase
	CanToggleGlobe            bool
	MainMenu                  bool
	HasCamera                 bool
	HasTarget                 bool
	TargetXY                  [2]float32
	Zoom, BaseTurn, BasePitch float32
}

func (v ViewState) GlobeUp() bool { return v.GlobePhase == GlobeFar || v.Projection == ProjectionGlobe }

func (v *ViewExchange) Publish(state ViewState) {
	if old := v.current.Load(); old == nil || *old != state {
		next := state
		v.current.Store(&next)
	}
}
func (v *ViewExchange) Read() (ViewState, bool) {
	if v != nil {
		if s := v.current.Load(); s != nil {
			return *s, true
		}
	}
	return ViewState{}, false
}
