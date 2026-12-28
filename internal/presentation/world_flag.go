package presentation

import (
	"errors"

	"bonasusx5/internal/gfc"
)

type WorldFlag struct {
	Current                   *WorldFlagCurrent
	UnitRevision              uint64
	Serial                    uint64
	Appearance                gfc.FlagAppearance
	PlotX, PlotY              int
	Point                     [3]float32
	PlotSize, Scale           float32
	Visible, Selected, Leader bool
	Badge                     FlagBadge
	UnitCount                 int
	SelectionGlow             bool
	Coins                     []int
	CoinKFM, GlowNIF          string
	CoinScale, GlowScale      float32
}

type FlagBadge uint8

const (
	FlagNoLeader FlagBadge = iota
	FlagGeneral
	FlagTrainedLeader
)

type WorldFlagCurrentDraw struct {
	State                  WorldFlag
	RenderClass, SourceKey int32
	DrawFlag               bool
	Packet                 *WorldFlagRenderPacket `json:"-"`
}

func (d *WorldFlagCurrentDraw) ValidateProjection() error {
	if d == nil || (d.State.Current == nil) == (d.Packet == nil) {
		return errors.New("WorldFlag DRAW requires exactly one immutable representation")
	}
	if d.Packet != nil {
		return d.Packet.validateHeader()
	}
	return d.State.Current.Validate()
}

type WorldFlagLifetimes struct {
	Complete bool
	Serials  []uint64
}
