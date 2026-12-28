// SPDX-License-Identifier: MIT
package session

type GameSetup struct {
	ScenarioEdits *ScenarioEdits `json:"-"`

	RememberForMap string `json:"-"`

	UseDefaultRules bool `json:",omitempty"`

	PlayerNames *[4]string `json:",omitempty"`

	AdvancedStartPoints *int32 `json:",omitempty"`

	MaxTurns *int32 `json:",omitempty"`

	WorldSettings                        *WorldSettings `json:",omitempty"`
	World, Climate, SeaLevel, Era, Speed string
	MapSeed, SyncSeed                    uint32

	MapOptions         []int32 `json:",omitempty"`
	Seats              []Seat
	Options, Victories map[string]bool
}
type Seat struct {
	Slot                                  int
	Team                                  *int
	Human                                 bool
	Civilization, Leader, Handicap, Color string
}
type SeatState struct {
	Slot, Team, NetID, Claim              int
	Human                                 bool
	Civilization, Leader, Handicap, Color string
}
type GameSetupResult struct {
	AdvancedStartPoints                  int32
	MaxTurns                             int32
	Stage                                string
	World, Climate, SeaLevel, Era, Speed string
	MapSeed, SyncSeed                    uint32
	ActivePlayer                         int
	Seats                                []SeatState
	Options, Victories                   map[string]bool
}

type ScenarioChoice struct {
	Slot                                        int
	Civilization, Leader, CivLabel, LeaderLabel string
	Human, Computer                             bool
}

type AdvancedSettings struct{ World, Era, Speed string }

type SetupItem struct {
	Type, Label string
	Players     int `json:",omitempty"`
}
type SetupField struct {
	Title   string
	Values  []SetupItem
	Default int

	Current *int32 `json:",omitempty"`
}
type SetupToggle struct {
	Type, Label string
	Enabled     bool
}
type SetupToggles struct {
	Title   string
	Choices []SetupToggle
}
type MenuSetup struct {
	CivilizationNames                                              map[string][2]string
	AdvancedOption, AdvancedLabel                                  string
	AdvancedDefault                                                int32
	AdvancedAxes                                                   AdvancedSettings
	LeaderButtons, LeaderPortraits, LeaderBackgrounds              map[string]string
	LeaderTraits, LeaderHelp, CivilizationHelp                     map[string]string
	LeaderCivilizations                                            map[string][]SetupItem
	World, Climate, SeaLevel, Era, Speed, Handicap                 SetupField
	Options, Victories                                             SetupToggles
	LeaderTitle, PlayersTitle, PlayerTitle, ClosedTitle, TeamTitle string
	StandardHandicap, AIHandicap                                   string
	AnyLeaderOption                                                string
	AnyLeaderDefault                                               bool
	Civilizations                                                  []ScenarioChoice
	Leaders                                                        []SetupItem
	MaxPlayers                                                     int
	Seats                                                          []ScenarioChoice
}
