package presentation

type RenderMask uint32

const (
	RenderCameraOverlay   RenderMask = 0x20000008
	RenderPlotBuilder     RenderMask = 0x128
	RenderPlotIndicators  RenderMask = 0x40000000
	InitialRenderMask     RenderMask = 0xffffffef
	RenderTerrainPlane    RenderMask = 0x2
	RenderWorld           RenderMask = 0x8
	RenderBridge          RenderMask = 0x04000008
	RenderWallParent      RenderMask = 0x08000008
	RenderWallShadow      RenderMask = 0x09000008
	RenderFeatureBody     RenderMask = 0x8208
	RenderUnitFigures     RenderMask = 0x1808
	RenderUnitFlag        RenderMask = 0x2000
	RenderSelectionCursor RenderMask = 0x10000
	RenderCulture         RenderMask = 0x20000
	RenderCityBillboard   RenderMask = 0x80000
)

type MapDisplay struct {
	BareMap         bool
	HideUnitFigures bool
}

func (m RenderMask) Shows(bits RenderMask) bool { return m&bits == bits }
