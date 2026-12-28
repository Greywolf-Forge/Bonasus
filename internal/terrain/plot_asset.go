package terrain

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type PlotAsset struct {
	acquired                      *nap.AcquiredPlotSource
	nodeContour                   *plotNodeContourCall
	Current                       *PlotCurrentAsset           `json:"-"`
	Metadata                      *nap.PlotMetadata           `json:"-"`
	CutTrees                      *nap.PlotCutRegistration    `json:",omitempty"`
	NodeTranslations              *nap.PlotNodeTranslations   `json:",omitempty"`
	ForceContour                  *string                     `json:",omitempty"`
	Replacement                   *PlotReplacement            `json:",omitempty"`
	Placement                     lsystem.DefinitionTransform `json:"-"`
	Piece                         *nap.PlotPiece              `json:",omitempty"`
	PlacedModel                   *nap.PlotModel              `json:"-"`
	Goal                          *lsystem.PlotGoalPlacement  `json:",omitempty"`
	LocalHeight                   float32                     `json:",omitempty"`
	LocalOffset                   [2]float32
	FacingDegrees                 float32
	Improvement, Goody, Riverside bool
	NIF, ShaderNIF, KFM           string
	ArtScale, GlobalScale         float32
	Sequence                      int
}

type plotNodeContourCall struct {
	name string
	site func() (nap.PlotContourSite, error)
}

func (a *PlotAsset) SetAcquiredPlot(source *nap.AcquiredPlotSource) {
	a.acquired = source
}

func (a *PlotAsset) SetNodeContour(name string, site func() (nap.PlotContourSite, error)) {
	a.nodeContour = &plotNodeContourCall{name: name, site: site}
}

func (a PlotAsset) RegisteredCuts() *nap.PlotCutRegistration {
	if a.Metadata != nil {
		return a.Metadata.CutTrees()
	}
	return a.CutTrees
}

func (a PlotAsset) ModelPath(vertexPrograms, pixel11 bool) string {
	if a.ShaderNIF != "" && vertexPrograms && pixel11 {
		return a.ShaderNIF
	}
	return a.NIF
}

func (a PlotAsset) AlignedLocals() nap.PlotNodeTranslations {
	if a.NodeTranslations == nil {
		return nil
	}
	return *a.NodeTranslations
}
