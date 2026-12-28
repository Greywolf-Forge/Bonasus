package presentation

import "image"

type FrozenBackground struct {
	Enabled      bool
	GlobeQuality int32
}

func (f FrozenBackground) Raster(width, height int) image.Point {
	if !f.Enabled || width < 1 || height < 1 {
		return image.Point{}
	}
	switch f.GlobeQuality {
	case 1:
		return image.Pt(1024, 1024)
	case 2:
		return image.Pt(512, 512)
	default:
		return image.Pt(width+width%2, height)
	}
}
