package lsystem

type CitySources struct {
	Serial           uint64
	Definition       *Definition
	Context          CityContext
	Plot             [2]int32
	BodyOrigin       [3]float32
	ContourOffset    float32
	PlotSize         float32
	RiverBank        CityRiverBank
	Wall             *CityWallSources
	Aqueduct         *CityAqueductSources
	Generics         int32
	Buildings        []CityBuilding
	Art              map[int32]CityBuildingArt
	Plan             CityGoals
	GenericDirectory string
	Detail           CityDetails
}

type CityDetails struct {
	LayoutSize, Twist, BuildingScale                          float32
	NodeWater, ProductionWater, RegionSwell, TreecutThreshold float32
	Coast                                                     *CitySpecialSources
}
