package gfc

import (
	"bonasusx5/internal/minimap"
	"errors"
	"image"
	"math"
)

type Minimap struct {
	Bounds           [4]float32
	Z                float32
	Mode             int32
	NoRender, Hidden bool
	External         bool
	Override         minimap.Edges
	Section          minimap.Section
	surface          *minimap.Surface
	camera           *minimapCameraState
}

func (m Minimap) Grid() image.Point {
	if m.surface == nil {
		return image.Point{}
	}
	return m.surface.Grid()
}
func (m Minimap) Viewport() *minimap.Viewport {
	if m.surface == nil || m.External || m.Mode == 2 || m.Mode == 3 {
		return nil
	}
	return m.surface.Viewport()
}
func (m Minimap) Frame() *minimap.Frame {
	if m.surface == nil {
		return nil
	}
	return m.surface.Latest()
}

func (o *Owner) BindMinimap(size func() (image.Point, image.Point, error), refresh func(*minimap.Surface) error) {
	o.minimapSize = size
	o.refreshMinimap = refresh
}
func (o *Owner) MainMinimap() (bool, *minimap.Surface) {
	s := o.mainScreen()
	if s == nil {
		return false, nil
	}
	return true, o.minimapWriter(s.Minimap.surface)
}
func (o *Owner) minimapWriter(surface *minimap.Surface) *minimap.Surface {
	if o.active && surface != nil {
		if _, ok := o.minimapBatches[surface]; !ok {
			if o.minimapBatches == nil {
				o.minimapBatches = make(map[*minimap.Surface]minimap.Batch)
			}
			o.minimapBatches[surface] = surface.BeginBatch()
		}
	}
	return surface
}
func (o *Owner) initMinimap(s *Screen, args []any) error {
	if o.minimapSize == nil || o.refreshMinimap == nil {
		return errors.New("minimap has no bound SDK map")
	}
	m := Minimap{Override: s.Minimap.Override, camera: newMinimapCameraState()}
	for i := range m.Bounds {
		v := args[i].(float64)
		if math.Abs(v) > math.MaxFloat32 {
			return errors.New("minimap endpoint outside the finite float32 domain")
		}
		m.Bounds[i] = float32(v)
	}
	if m.Bounds[1] < m.Bounds[0] || m.Bounds[3] < m.Bounds[2] || math.Abs(args[4].(float64)) > math.MaxFloat32 {
		return errors.New("invalid minimap presentation bounds")
	}
	m.Z = float32(args[4].(float64))
	grid, target, err := o.minimapSize()
	if err != nil {
		return err
	}
	m.surface, err = minimap.New(grid, target)
	if err != nil {
		return err
	}

	s.Minimap = m
	if err = o.refreshMinimap(m.surface); err != nil {
		s.Minimap = Minimap{}
		return err
	}
	if _, pending := o.minimapBatches[m.surface]; !pending {
		m.surface.Seal()
	}

	if err = s.put(ScreenWidget{Kind: "LiveMinimap", Z: args[4].(float64), ordinaryRootBand: true}); err != nil {
		s.Minimap = Minimap{}
		return err
	}
	return nil
}

func (o *Owner) ReplayMinimap() (*minimap.Surface, error) {
	s := o.mainScreen()
	if s == nil || s.Minimap.surface == nil {
		return nil, errors.New("main screen has no replay minimap base")
	}
	if s.Minimap.NoRender || s.Minimap.External {
		return nil, errors.New("selected minimap suppresses the full replay capture")
	}
	return s.Minimap.surface, nil
}
func (o *Owner) MainMinimapHandle() uint64 {
	s := o.mainScreen()
	if s == nil || s.Minimap.surface == nil {
		return 0
	}
	return s.handle
}
func (o *Owner) BindMinimapView(shown func() (bool, error), section func(Minimap, bool, bool) (minimap.Section, error)) {
	o.minimapShown = shown
	o.minimapSection = section
}
func (o *Owner) updateMinimapSection(s *Screen, whole, outside bool) error {
	if s.Minimap.surface == nil {
		return nil
	}
	if o.minimapShown == nil || o.minimapSection == nil {
		return errors.New("minimap section has no live view owner")
	}
	if s.mainSlot {
		shown, e := o.minimapShown()
		if e != nil || !shown {
			return e
		}
	}
	section, e := o.minimapSection(s.Minimap, whole, outside)
	if e == nil {
		s.Minimap.Section = section
	}
	return e
}

func (o *Owner) MinimapSurfaces(fog bool) []*minimap.Surface {
	main := o.mainScreen()
	if fog && main == nil {
		return nil
	}
	var out []*minimap.Surface
	appendChild := func(s *Screen) {
		if s != nil && s.Minimap.surface != nil {
			out = append(out, o.minimapWriter(s.Minimap.surface))
		}
	}
	appendChild(main)
	for _, id := range o.screenOrder {
		s, _ := o.findScreen(id)
		appendChild(s)
	}
	return out
}

func (o *Owner) FullMinimapTargets() []*minimap.BaseRequest {
	var out []*minimap.BaseRequest
	appendChild := func(s *Screen) {
		if s != nil && s.Minimap.surface != nil && !s.Minimap.NoRender && !s.Minimap.External {
			out = append(out, s.Minimap.surface.RequestBase())
		}
	}
	appendChild(o.mainScreen())
	for _, id := range o.screenOrder {
		s, _ := o.findScreen(id)
		appendChild(s)
	}
	return out
}
func (m Minimap) Base() *minimap.Base {
	if m.surface == nil {
		return nil
	}
	return m.surface.Base()
}

type MinimapPointer struct {
	Local   [2]float32
	Section minimap.Section
	Drag    bool
}

func (o *Owner) MinimapInput(i Input) (int32, Minimap, error) {
	current := o.Snapshot()
	if !i.IsScreen() || current == nil || current.source != i.Frame.source || i.Minimap == nil || current.BlocksScreenKeys() || i.Frame.BlocksScreenKeys() {
		return 0, Minimap{}, ErrRetiredScreenInput
	}
	old, now := i.Frame.screens[i.Dialog], current.screens[i.Dialog]
	if now == nil || !old.Active || !now.Active || old.activation != now.activation || now.Minimap.Hidden || now.Minimap.surface == nil || now.Minimap.surface != old.Minimap.surface || now.Minimap.Mode != old.Minimap.Mode {
		return 0, Minimap{}, ErrRetiredScreenInput
	}
	if now.Minimap.External {
		a, had := old.named[archiveImageName]
		b, has := now.named[archiveImageName]
		if !had || !has || now.Widgets[b].Hidden || now.Widgets[b].Disabled || old.Widgets[a].incarnation != now.Widgets[b].incarnation {
			return 0, Minimap{}, ErrRetiredScreenInput
		}
	}
	return old.ID, old.Minimap, nil
}
