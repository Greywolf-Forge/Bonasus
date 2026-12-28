//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type worldFlagDrawCalls struct {
	flag    *worldFlagRecord
	camera  presentation.WorldFrame
	publish func(*presentation.WorldFlagCurrentDraw) error
}

func (c worldFlagDrawCalls) visible() (bool, error)   { return c.flag.SpatialVisible() }
func (c worldFlagDrawCalls) flags() uint32            { return c.flag.SpatialFlags() }
func (c worldFlagDrawCalls) rootPresent() bool        { return c.flag.SpatialRootPresent() }
func (c worldFlagDrawCalls) beforeDraw() error        { return nil }
func (c worldFlagDrawCalls) priority() (int32, error) { return 0, nil }
func (c worldFlagDrawCalls) class() int32             { return c.flag.SpatialRenderClass() }
func (c worldFlagDrawCalls) root() int {
	root, _ := c.flag.current.Root()
	return root
}
func (c worldFlagDrawCalls) drawFlag() (bool, error) { return true, nil }
func (c worldFlagDrawCalls) debugEnabled() bool      { return c.flag.host.render.mask&0x10 != 0 }
func (c worldFlagDrawCalls) debug() error            { return nil }
func (c worldFlagDrawCalls) emit(root int, class, key int32, drawFlag bool) error {
	f := c.flag
	if err := f.check(); err != nil {
		return err
	}
	actual, err := f.current.Root()
	if err != nil {
		return err
	}
	if actual != root || c.publish == nil || f.state.Serial == 0 {
		return errors.New("WorldFlag draw lost its actual root or publication receiver")
	}
	if !drawFlag {
		return errors.New("WorldFlag vA0 changed its source-qualified true result")
	}
	if err = f.current.Tree().PrepareDraw(root); err != nil {
		return f.failed("flag: prepare draw", err)
	}
	packet, err := f.current.CapturePreparedRenderPacket(c.camera)
	f.traceSourceLifecycle("capture.return", worldFlagTraceContext{captureReturned: true, packet: packet, sourceKey: key, renderClass: class}, err)
	if err != nil {
		return f.failed("flag: capture draw data", err)
	}

	state := f.state
	state.Current = nil
	state.Coins = slices.Clone(state.Coins)
	state.Visible = true
	state.Selected = f.current.Fields().Flags&0x80 != 0
	hidden, err := f.current.GlowHidden()
	if err != nil {
		return err
	}
	state.SelectionGlow = !hidden
	return c.publish(&presentation.WorldFlagCurrentDraw{State: state, RenderClass: class, SourceKey: key, DrawFlag: drawFlag, Packet: packet})
}
func (h *services) drawWorldFlag(p gamecore.Provider, f *worldFlagRecord, camera presentation.WorldFrame, publish func(*presentation.WorldFlagCurrentDraw) error) error {
	if err := Check(p); err != nil {
		return err
	}
	return f.failed("flag: draw model", drawEntityModel[int](worldFlagDrawCalls{flag: f, camera: camera, publish: publish}))
}
