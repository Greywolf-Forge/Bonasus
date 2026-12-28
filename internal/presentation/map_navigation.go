package presentation

type MapNavigation struct {
	Left, Right, Up, Down bool
	PageUp, PageDown      bool
	Shift, Ctrl           bool
	Inside, Fullscreen    bool
	X, Y                  float64
	FlightDX, FlightDY    float32
}

func (z OrdinaryZoom) Scroll(in MapNavigation, width, height int, seconds float64) (dx, dy float32) {
	edges := in.Inside && (in.Fullscreen || z.lens.windowScroll) &&
		in.X >= 0 && in.X < float64(width) && in.Y >= 0 && in.Y < float64(height)
	keys := !in.Shift && !in.Ctrl
	right := keys && in.Right || edges && in.X >= float64(width-10)
	left := keys && in.Left || edges && in.X < 10
	up := in.Up || edges && in.Y < 10
	down := in.Down || edges && in.Y >= float64(height-10)
	axis := func(positive, negative bool) float32 {
		if positive == negative {
			return 0
		}
		if positive {
			return 1
		}
		return -1
	}
	speed := z.lens.minScroll + (z.lens.maxScroll-z.lens.minScroll)*float64(z.desired.Zoom)
	plots := float32(speed * min(.3, max(0, seconds)) / z.lens.plotSize)
	return axis(right, left) * plots, axis(down, up) * plots
}
