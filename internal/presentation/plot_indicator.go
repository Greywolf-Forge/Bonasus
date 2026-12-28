package presentation

type StrategyLine struct {
	Color  [4]float32
	Points [][3]float32
}

type IndicatorSize struct {
	OnScreen, OffScreen float32
}

type PlotIndicators struct {
	Size                 IndicatorSize
	Lines                []StrategyLine
	LineRevision         uint64
	LineViewer           int32
	Name                 string
	Option               int
	PlotSize             float32
	Arrow, Overlay, Mask string
	Colors               [][4]float32
	Items                []PlotIndicator
}

type IndicatorVisibility int

const (
	IndicatorAlways IndicatorVisibility = iota
	IndicatorOnScreen
	IndicatorOffScreen
	IndicatorOnGlobe
	IndicatorNever
)

type PlotIndicator struct {
	Visibility IndicatorVisibility
	Point      [2]float32
	Color      [3]float32
	Icon, Help string
}
