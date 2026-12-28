package gfc

type PlotPoint struct {
	X, Y  int32
	Point [3]float32
}

type PlotGraphic struct {
	PlotPoint
	Distance    int32
	RenderUnits bool
}
