//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/minimap"
	"errors"
)

func WithMinimapChanges(p gamecore.Provider, submit func(*minimap.Surface) error, run func() error) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if h.partialMinimap != nil || submit == nil || run == nil {
		return errors.New("invalid minimap change consumer")
	}
	h.partialMinimap = submit
	defer func() { h.partialMinimap = nil }()
	return run()
}

func RefreshMinimap(p gamecore.Provider, s *minimap.Surface) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if h.partialMinimap == nil {
		return errors.New("changed minimap has no graphical scene consumer")
	}
	if s.Drawing() {
		return nil
	}
	return h.partialMinimap(s)
}

func (h *services) noteMinimapPlot(x, y int) error {
	if h.changedMinimaps == nil {
		return nil
	}
	for _, s := range h.changedMinimaps() {
		if err := s.MarkPlot(x, y); err != nil {
			return err
		}
	}
	if h.worldBuilder {
		h.builderMinimap = true
	}
	return nil
}

func RefreshBuilderMinimap(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if !h.builderMinimap || h.changedMinimaps == nil {
		return nil
	}
	if h.partialMinimap == nil {
		return errors.New("WorldBuilder minimap refresh has no scene consumer")
	}
	waiting := false
	for _, s := range h.changedMinimaps() {
		if s.PendingPlots().Empty() {
			continue
		}
		if s.Drawing() {
			waiting = true
			continue
		}
		if err := h.partialMinimap(s); err != nil {
			return err
		}
	}
	h.builderMinimap = waiting
	return nil
}
