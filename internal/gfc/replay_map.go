package gfc

import (
	"bonasusx5/internal/codec/bc"
	"bonasusx5/internal/minimap"
	"errors"
	"fmt"
	"image"
	"math"
)

const archiveImageName = "_FXS_Screen_Bogus_Minimap_Name"

func (s *Screen) archiveFront() (int, bool, error) {
	if !s.Minimap.External {
		return 0, false, nil
	}
	pos, ok := s.named[archiveImageName]
	if !ok || s.Widgets[pos].Kind != "ReplayMap" {
		return 0, false, errors.New("missing archive image receiver")
	}
	move := false
	for _, peer := range s.Widgets[pos+1:] {
		if s.siblingParent(peer) != "" {
			continue
		}
		if !peer.ordinaryRootBand {
			return 0, false, fmt.Errorf("unresolved GFC sibling order flags for archive and %s (%s)", peer.Name, peer.Kind)
		}
		move = true
	}
	return pos, move, nil
}

func (o *Owner) setMinimapMap(s *Screen, w, h, side int32, blocks []byte, bounds [4]int32, z float64) error {
	if w <= 0 || h <= 0 || side <= 0 || bounds[0] >= bounds[1] || bounds[2] >= bounds[3] || math.Abs(z) > math.MaxFloat32 {
		return errors.New("invalid archived minimap or widget dimensions")
	}
	rgba, err := bc.DecodeBC1(uint32(side), uint32(side), 1, blocks)
	if err != nil {
		return err
	}
	target := image.Pt(int(side), int(side))
	surface, err := minimap.New(image.Pt(int(w), int(h)), target)
	if err != nil {
		return err
	}
	if err = surface.RequestBase().Publish(&image.NRGBA{Pix: rgba, Stride: 4 * int(side), Rect: image.Rectangle{Max: target}}); err != nil {
		return err
	}
	surface.Seal()
	m := Minimap{surface: surface, Override: s.Minimap.Override, Z: float32(z), External: true}
	for i, x := range bounds {
		m.Bounds[i] = float32(x)
	}

	rect := Rect{X: bounds[0], Y: bounds[2], Width: bounds[1] - bounds[0], Height: bounds[3] - bounds[2]}
	if err := s.put(ScreenWidget{Kind: "ReplayMap", Name: archiveImageName, Rect: rect, Z: z, ordinaryRootBand: true}); err != nil {
		return err
	}
	s.Minimap = m
	return nil
}

func (m Minimap) ArchiveSection(whole, outside bool) (minimap.Section, error) {
	if !m.External {
		return minimap.Section{}, errors.New("minimap is not bound to an archive")
	}
	return minimap.ComputeSection(m.Grid(), false, false, [2]float32{1, 1}, m.Bounds, m.Override, whole, outside, nil)
}
