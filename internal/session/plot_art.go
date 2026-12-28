//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "plot_art.h"
#include "plot_builder.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"errors"
)

type plotFallbackBorrow struct {
	registry *entityRegistry
	binding  *entityBinding
	body     *terrain.PlotBody
	layout   *terrain.PlotLayout
	current  *terrain.PlotCurrentBuilder
	request  *terrain.PlotRegionRequest
	reply    *terrain.PlotRegionReply
}

func (o plotFallbackBorrow) check() error {
	b := o.binding
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if o.registry == nil || b == nil || b.Removed || b.Kind != PlotParentEntity ||
		o.body == nil || o.layout == nil || o.current == nil || o.request == nil ||
		b.PlotBody != o.body || b.plotCurrent != o.current ||
		o.registry.byHolder[o.registry.plotHolders[o.body.Serial]] != b ||
		o.body.Preparing != o.layout || o.body.RegionRequest != o.request ||
		b.plotReply != o.reply || b.plotRebuild != plotPlacementCompleting ||
		len(o.registry.plotQueue) == 0 || o.registry.plotQueue[0] != o.request {
		return errors.New("Plot fallback lost its exact entered placement owner")
	}
	return nil
}

func (o plotFallbackBorrow) call(leaf func() error) (err error) {
	defer func() {
		if o.binding != nil {
			if o.binding.plotFailure == nil && err != nil {
				o.binding.plotFailure = err
			}
			if o.binding.plotFailure != nil {
				err = o.binding.plotFailure
			}
		}
	}()
	if err := o.check(); err != nil {
		return err
	}
	if leaf == nil {
		return errors.New("Plot fallback has no actual source leaf")
	}
	if err = leaf(); err != nil {
		return err
	}
	return o.check()
}

func (h *services) plotFallbackCall(p gamecore.Provider, o plotFallbackBorrow, leaf func() error) error {
	return o.call(func() error {
		if err := h.requirePlotVisibleOwner(p, o.binding); err != nil {
			return err
		}
		if err := leaf(); err != nil {
			return err
		}
		return h.requirePlotVisibleOwner(p, o.binding)
	})
}

func (h *services) plotFallbackSource(p gamecore.Provider, o plotFallbackBorrow, selection terrain.PlotLayout, improvement bool) terrain.PlotFallbackSource {
	id := selection.Bonus
	if improvement {
		id = selection.Improvement
	}
	var info C.uintptr_t
	var river *terrain.PlotRiversideSource
	if improvement {
		river = h.plotRiversideSource(p, o)
	}
	call := func(leaf func() error) error { return h.plotFallbackCall(p, o, leaf) }
	return terrain.PlotFallbackSource{
		RiverPlacement: river,

		ImprovementWorked: selection.ImprovementWorked,
		Read: func(out *terrain.PlotAsset) (string, error) {
			if out == nil || out.Improvement != improvement || id < 0 {
				return "", errors.New("invalid Plot fallback source selection")
			}
			if err := call(func() error {
				if info != 0 {
					return errors.New("Plot fallback source was already entered")
				}
				var f C.x5_failure
				if C.x5_plot_fallback_info_v1(p.Handle, p.Base, truth(improvement), C.int(id), &info, &f) == 0 {
					return errors.New(C.GoString(&f.text[0]))
				}
				return nil
			}); err != nil {
				return "", err
			}
			if improvement {
				if err := call(func() error {
					var value C.int
					var f C.x5_failure
					if C.x5_plot_fallback_goody_v1(p.Handle, p.Base, C.int(id), &value, &f) == 0 {
						return errors.New(C.GoString(&f.text[0]))
					}
					out.Goody = value != 0
					return nil
				}); err != nil {
					return "", err
				}
				if out.Goody {
					var x, y C.int
					if err := call(func() error {
						var f C.x5_failure
						if C.x5_plot_tree_position_v1(p.Handle, p.Base, C.uintptr_t(o.binding.sdk), &x, &y, &f) == 0 {
							return errors.New(C.GoString(&f.text[0]))
						}
						return nil
					}); err != nil {
						return "", err
					}
					if err := call(func() error { return h.forceTreeOffsets(int(x), int(y)) }); err != nil {
						return "", err
					}
				}
			}
			var a C.x5_plot_asset
			if err := call(func() error {
				var f C.x5_failure
				if C.x5_plot_fallback_art_v1(p.Handle, p.Base, truth(improvement), info, &a, &f) == 0 {
					return errors.New(C.GoString(&f.text[0]))
				}
				return nil
			}); err != nil {
				return "", err
			}
			out.ArtScale, out.GlobalScale = float32(a.art_scale), float32(a.global_scale)
			for _, field := range []struct {
				source *C.char
				dest   *string
			}{{a.nif, &out.NIF}, {a.shader_nif, &out.ShaderNIF}, {a.kfm, &out.KFM}} {
				value, err := h.codePage.Decode([]byte(C.GoString(field.source)))
				if err != nil {
					return "", err
				}
				*field.dest = value
			}
			switch {
			case improvement && !selection.ImprovementWorked:
				out.Sequence = 2
			case improvement:
				out.Sequence = 3
			case !selection.BonusImproved:
				out.Sequence = 1
			case !selection.BonusWorked:
				out.Sequence = 2
			default:
				out.Sequence = 3
			}
			if out.ShaderNIF != "" && out.ShaderNIF != out.NIF && !h.render.live {
				return "", errors.New("Plot fallback requires observed renderer shader capabilities")
			}
			if err := o.check(); err != nil {
				return "", err
			}
			return out.ModelPath(h.render.plotShaders, h.render.plotShaders), nil
		},
		Riverside: func() (bool, error) {
			var value C.int
			err := call(func() error {
				if !improvement || info == 0 {
					return errors.New("Plot Riverside has no retained ImprovementInfo")
				}
				var f C.x5_failure
				if C.x5_plot_fallback_riverside_v1(p.Handle, p.Base, info, &value, &f) == 0 {
					return errors.New(C.GoString(&f.text[0]))
				}
				return nil
			})
			return value != 0, err
		},
	}
}
