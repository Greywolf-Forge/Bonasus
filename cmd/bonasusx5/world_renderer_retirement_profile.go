//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import "time"

type profileRendererRetirement struct {
	Operation                  string
	WaitNS, BackendNS, ReplyNS int64
	Failed                     bool
}

type rendererRetirementTiming struct {
	accepted  time.Time
	backendNS int64
}

func (r geometryRequest) startRetirementTiming() {
	if r.retirementTiming != nil {
		r.retirementTiming.accepted = time.Now()
	}
}
func (r geometryRequest) finishRetirementTiming() {
	if r.retirementTiming != nil {
		r.retirementTiming.backendNS = time.Since(r.retirementTiming.accepted).Nanoseconds()
	}
}

func retirementOperationName(r geometryRequest) string {
	switch r.operation {
	case retireEffectGeometry:
		return "effect"
	case retireMaterialGeometry:
		return "material"
	case retireCurrentGeometryDraw:
		return "geometry_draw"
	case retireGeometryData:
		return "geometry_data"
	case retireParticleGeometryData:
		return "particle_data"
	case retireSkinGeometry:
		return "skin"
	case retireSkinPartitionGeometry:
		return "skin_partition"
	case sourceTextureGeometry:
		return "source_texture"
	default:
		return "unknown"
	}
}

func (b *worldLink) retirementGeometryRequest(request geometryRequest) geometryReply {
	var start time.Time
	if b.profiler != nil && b.profiler.UnitPalettes {
		start = b.profiler.simStart()
	}
	if !start.IsZero() {
		request.retirementTiming = new(rendererRetirementTiming)
	}
	if err := b.beginRendererRetirementSegment(); err != nil {
		if !start.IsZero() {
			b.profiler.simEnd("renderer_retirement_begin_refused", start, -1, false)
		}
		return geometryReply{err: err}
	}
	b.geometry <- request
	reply := <-request.reply
	if !start.IsZero() {
		if sample := b.profiler.simEnd("renderer_retirement", start, -1, false); sample != nil {
			timing := request.retirementTiming
			wait := timing.accepted.Sub(start).Nanoseconds()
			sample.RendererCall = &profileRendererRetirement{
				Operation: retirementOperationName(request), WaitNS: wait,
				BackendNS: timing.backendNS, ReplyNS: sample.WallNS - wait - timing.backendNS,
				Failed: reply.err != nil,
			}
		}
	}
	return reply
}
