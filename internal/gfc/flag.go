package gfc

type FlagAppearance struct {
	GraphicsLevel                             int32
	GraphicsKnown                             bool
	Player, Era, EraCount                     int32
	PlayerColor, PrimaryColor, SecondaryColor int32
	Primary, Secondary                        [4]float32
	White                                     bool
	ArtType, KFM, Decal                       string
}
type FlagLookup func(player int32) (FlagAppearance, error)

func (o *Owner) BindFlags(lookup FlagLookup) { o.flagLookup = lookup }
