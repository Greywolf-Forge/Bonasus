package gfc

type BuildingPreview struct {
	Type                  int32
	NIF, KFM, LSystem     string
	Scale, InterfaceScale float32
	Domain                int
	NoRotate              bool
}

type InfoGraphicKind uint8

const (
	InfoGraphicBonus InfoGraphicKind = iota
	InfoGraphicImprovement
)

type WidgetShow int32

const (
	WidgetShowNone WidgetShow = iota
	WidgetShowLand
	WidgetShowWater
)

type InfoPreview struct {
	Kind                  InfoGraphicKind
	Type                  int32
	Show                  WidgetShow
	NIF, KFM              string
	Scale, InterfaceScale float32
}

type SpaceShipPreview struct {
	Project, Part, Art, UpAxis int32
	FileRow, ComponentRow      int
	KFM, Node                  string
}

type ModelGraphic struct {
	Building             *BuildingPreview
	Info                 *InfoPreview
	Ship                 *SpaceShipPreview
	Environment, Texture string
	Primary              [4]float32
	Attachments          []string
	Rate                 float32
}

func (o *Owner) BindModelGraphic(lookup func() (ModelGraphic, error)) { o.modelSource = lookup }

func (o *Owner) BindBuildingGraphic(f func(int32, bool) (ModelGraphic, error)) { o.buildingSource = f }

func (o *Owner) BindSpaceShipGraphic(f func(int32, int32) (ModelGraphic, error)) { o.shipSource = f }

func (o *Owner) BindInfoGraphic(f func(InfoGraphicKind, int32, bool) (ModelGraphic, error)) {
	o.infoSource = f
}
