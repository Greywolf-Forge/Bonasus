//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "window.h"
*/
import "C"
import (
	"errors"
	"time"

	"bonasusx5/internal/platform"
)

type AssetPhase struct {
	Calls, Bytes, WallNS uint64
}

type DDSWork struct {
	CacheHits             uint64
	Read, Convert, Submit AssetPhase
}

type UnitDrawPhase struct {
	Calls, Errors, Bytes, WallNS uint64
}

func (p *UnitDrawPhase) record(since time.Time, bytes int, failed bool) {
	if since.IsZero() {
		return
	}
	p.Calls++
	p.WallNS += uint64(time.Since(since))
	if failed {
		p.Errors++
	} else {
		p.Bytes += uint64(bytes)
	}
}

type UnitDrawWork struct {
	LastAttempt                              *UnitDrawAttempt `json:",omitempty"`
	Frames, RepeatedOrdinals                 uint64
	ViewConstruct, ViewObserve               UnitDrawPhase
	PalettePrepare, PaletteGather, Residency UnitDrawPhase
	EffectBindInclusive, NativeSubmit        UnitDrawPhase
	ResidentHits, ResidentPending            uint64
	ResidentColdQueued, ResidentCompleted    uint64
	ResidentColdBytes                        uint64

	SourceSnapshotMaterialsCreated, SourceNativeCompletedParts uint64
}

func (w *Window) assetStart() time.Time {
	if w.measureAssets {
		return time.Now()
	}
	return time.Time{}
}

func (p *AssetPhase) record(since time.Time, bytes int) {
	if !since.IsZero() {
		p.Calls++
		p.Bytes += uint64(bytes)
		p.WallNS += uint64(time.Since(since))
	}
}

type BackendSample struct {
	Iteration               IterationTiming
	VariantCalls, VariantNS uint64
	VSync                   int64
	Drawn                   int64
	RootCPUms, RootGPUms    float64

	LastRenderObjects, LastRenderPrimitives, LastRenderDrawCalls uint64

	Pipelines struct{ Canvas, Mesh, Surface, Draw, Specialization uint64 }

	TrackedTextureInclRenderbufferBytes, TrackedBufferBytes, TrackedTotalBytes uint64

	DDS DDSWork

	UnitDraw UnitDrawWork

	CanvasShaderRequests, CanvasShaderBuilds uint64
}

func (w *Window) MeasureFrames(enabled bool) error {
	if err := w.check(); err != nil {
		return err
	}
	var mode C.int
	if enabled {
		mode = 1
	}
	var f C.x5_win_error
	if C.x5_frame_timing(w.native, mode, nil, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	w.measureAssets = enabled
	w.iterationTiming = IterationTiming{}
	w.assetWork = DDSWork{}
	w.unitDrawWork = UnitDrawWork{}
	return nil
}
func (w *Window) FrameTiming() (BackendSample, error) {
	if err := w.check(); err != nil {
		return BackendSample{}, err
	}
	var f C.x5_win_error
	var v C.x5_frame_sample
	if C.x5_frame_timing(w.native, -1, &v, &f) == 0 {
		return BackendSample{}, errors.New(C.GoString(&f.text[0]))
	}
	iteration := w.iterationTiming
	w.iterationTiming = IterationTiming{}
	work, unitWork := w.assetWork, w.unitDrawWork
	w.assetWork = DDSWork{}
	w.unitDrawWork = UnitDrawWork{}
	sample := BackendSample{
		Iteration: iteration, DDS: work,
		UnitDraw:     unitWork,
		VariantCalls: uint64(v.variant_calls), VariantNS: uint64(v.variant_ns),
		CanvasShaderRequests: w.textures.shaderRequests, CanvasShaderBuilds: uint64(len(w.textures.shaders)),
		Drawn: int64(v.drawn), VSync: int64(v.vsync), RootCPUms: float64(v.cpu_ms), RootGPUms: float64(v.gpu_ms),
		LastRenderObjects: uint64(v.last_render_objects), LastRenderPrimitives: uint64(v.last_render_primitives), LastRenderDrawCalls: uint64(v.last_render_draw_calls),
		TrackedTextureInclRenderbufferBytes: uint64(v.tracked_texture_incl_renderbuffer_bytes), TrackedBufferBytes: uint64(v.tracked_buffer_bytes), TrackedTotalBytes: uint64(v.tracked_total_bytes),
	}
	sample.Pipelines.Canvas = uint64(v.pipeline_canvas)
	sample.Pipelines.Mesh = uint64(v.pipeline_mesh)
	sample.Pipelines.Surface = uint64(v.pipeline_surface)
	sample.Pipelines.Draw = uint64(v.pipeline_draw)
	sample.Pipelines.Specialization = uint64(v.pipeline_specialization)
	return sample, nil
}

func (w *Window) SetVSync(enabled bool) error {
	if w.vsyncDisabled == !enabled {
		return nil
	}
	mode := int64(0)
	if enabled {
		mode = 1
	}
	if _, _, err := w.setWindowVSyncMode(0, mode); err != nil {
		return err
	}
	w.vsyncDisabled = !enabled
	return nil
}

func (w *Window) setWindowVSyncMode(windowID, mode int64) (int64, int64, error) {
	if err := w.check(); err != nil {
		return -1, -1, err
	}

	if windowID < 0 || mode < 0 || mode > 3 {
		return -1, -1, errors.New("invalid explicit WindowID or VSync mode")
	}
	var before, after C.int64_t
	var failure C.x5_win_error
	var ok C.int
	unwindErr := w.withNativeCall(func() {
		ok = C.x5_window_set_vsync_mode_v1(w.native, C.int64_t(windowID), C.int64_t(mode),
			&before, &after, &failure)
	})
	var callErr error
	if ok == 0 {
		callErr = errors.New(C.GoString(&failure.text[0]))
	}
	return int64(before), int64(after), errors.Join(callErr, unwindErr)
}

type IterationTiming struct {
	Native, PreDraw, SourceBegin, SourceDraw, SourceEnd IterationPhase
}

type IterationPhase struct {
	Calls, WallNS int64
	ThreadCPUNS   int64
}

type iterationMark struct {
	phase *IterationPhase
	wall  time.Time
	cpu   int64
}

func iterationCPU() int64 {
	ns, err := platform.IterationCPU()
	if err != nil {
		return -1
	}
	return ns
}

func (p *IterationPhase) start() iterationMark {
	return iterationMark{p, time.Now(), iterationCPU()}
}

func (m iterationMark) finish() {
	cpu := iterationCPU()
	p := m.phase
	p.Calls++
	p.WallNS += time.Since(m.wall).Nanoseconds()
	if m.cpu < 0 || cpu < m.cpu {
		p.ThreadCPUNS = -1
	} else if p.ThreadCPUNS >= 0 {
		p.ThreadCPUNS += cpu - m.cpu
	}
}
