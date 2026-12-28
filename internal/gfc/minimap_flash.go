package gfc

import (
	"bonasusx5/internal/minimap"
	"errors"
)

func (o *Owner) BindMinimapRefresh(refresh func(*minimap.Surface) error) {
	o.refreshChangedMinimap = refresh
}

func (o *Owner) BindMinimapColors(territory func(*minimap.Surface, int, float32) error, clear func() ([4]float32, error)) {
	o.plotTerritory, o.minimapClearColor = territory, clear
}

func (o *Owner) changeMinimap(s *Screen, method string, args []any) error {
	target := o.minimapWriter(s.Minimap.surface)
	if target == nil {
		return nil
	}
	integer := func(i int) int { return int(args[i].(int32)) }
	number := func(i int) float32 { return float32(args[i].(float64)) }
	switch method {
	case "updateMinimapColorFromMap":
		if o.plotTerritory == nil {
			return errors.New("minimap has no active territory map")
		}
		return o.plotTerritory(target, integer(0), number(1))
	case "minimapClearAllFlashingTiles":
		return target.ClearFlashes()
	case "updateMinimap":
		m := s.Minimap
		if !m.External && m.Mode != 2 && m.Mode != 3 && o.minimapSelection == nil {
			return errors.New("live minimap update requires the ordinary camera indicator")
		}
		if err := o.advanceMinimap(m, number(0)); err != nil {
			return err
		}
		if target.PendingPlots().Empty() {
			return nil
		}

		if m.External || m.NoRender {
			target.DiscardChanged()
			return nil
		}
		if o.refreshChangedMinimap == nil {
			return errors.New("changed minimap has no scene refresh receiver")
		}
		return o.refreshChangedMinimap(target)
	}
	if o.lookupColor == nil {
		return errors.New("minimap requires active SDK ColorInfo")
	}
	if method == "setMinimapColor" {
		if integer(3) == -1 {
			if o.minimapClearColor == nil {
				return errors.New("minimap has no active COLOR_CLEAR")
			}
			color, err := o.minimapClearColor()
			if err != nil {
				return err
			}
			return target.SetColor(integer(0), integer(1), integer(2), color, 1)
		}
		color, err := o.lookupColor(args[3].(int32))
		if err != nil {
			return err
		}
		return target.SetColor(integer(0), integer(1), integer(2), color, number(4))
	}
	color, err := o.lookupColor(args[2].(int32))
	if err != nil {
		return err
	}
	return target.FlashPlot(integer(0), integer(1), color, number(3))
}
