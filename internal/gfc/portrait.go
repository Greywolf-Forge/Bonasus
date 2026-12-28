package gfc

type UnitPortrait struct {
	Invocation                            *UnitPortraitInvocation
	TypeOnly                              bool
	Owner, ID, Era, UnitType, Color, Mode int32
	Primary                               [4]float32
	NIF, ShaderNIF, KFM, Light            string
	Scale, InterfaceScale                 float32
}
type PortraitLookup func(owner, id int32) (UnitPortrait, error)

type PortraitTypeLookup func(unitType int32) (UnitPortrait, error)

func (o *Owner) BindPortraitTypes(lookup PortraitTypeLookup) { o.portraitTypeLookup = lookup }

func (o *Owner) BindPortraits(lookup PortraitLookup) { o.portraitLookup = lookup }
