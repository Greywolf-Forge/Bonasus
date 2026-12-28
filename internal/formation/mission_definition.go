// SPDX-License-Identifier: MIT
package formation

import "slices"

type BattleRound struct {
	Wave          int
	Ranged        bool
	Killed, Alive [2]int
}
type MissionParticipant struct {
	Owner, Unit int
	Entity      uint64
}
type DefinitionKind int

const (
	BaseDefinition DefinitionKind = iota
	GroundBattle
	AirDefinition
)

type MissionDefinition struct {
	Kind                      DefinitionKind
	Mission                   int
	Seconds                   float32
	Plot                      [2]int
	Participants              [2]MissionParticipant
	HasPlot, AdvanceSquare    bool
	RangedRounds, MeleeRounds int
	Damage                    [2][3]int
	FirstStrikes, AirDamage   [2]int
	Rounds                    []BattleRound
}

func (d MissionDefinition) Clone() MissionDefinition {
	d.Rounds = slices.Clone(d.Rounds)
	return d
}
