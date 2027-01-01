// SPDX-License-Identifier: MIT

package playwatch

import (
	"runtime"
	"sync/atomic"
)

type Lane uint8

const (
	Screen Lane = iota
	Display
	Simulation
	File
	laneCount
)

type Stage uint8

const (
	Idle Stage = iota
	Open
	Setup
	Menu
	Loading
	World
	Closing
	Poll
	Iteration
	Geometry
	Textures
	ScreenDraw
	Bootstrap
	NewGame
	Restore
	Update
	Interface
	SaveManual
	SaveAuto
	ReadSave
	SaveWrite
	Dispatch
	FrameWait
	InputBatch
	Prepare
	Resolution
	PlotRegions
	GameTick
	Studio
	Intro
	MainMenu
	MenuTask
	MenuScene
	MenuChoice
	Advance
	Movie
	Controls
	Other
	Shaders
	FramePending
	FrameBlocked
	FrameApply
	stageCount
)

type record struct {
	magic      uint64
	owner      atomic.Uint64
	deviceSize atomic.Uint32
	device     [256]byte
	stages     [laneCount]atomic.Uint64
	iterations atomic.Uint64
	polls      atomic.Uint64
	turn       atomic.Uint64
}

var current *record

func OpenWindow(thread int, vulkan bool) {
	if runtime.GOOS != "windows" || current == nil {
		return
	}
	mode := uint64(0)
	if vulkan {
		mode = 1 << 32
	}
	Screen.Mark(Open)
	current.owner.Store(mode | uint64(uint32(thread)))
}

func Device(adapter string) {
	if runtime.GOOS != "windows" || current == nil || current.deviceSize.Load() != 0 {
		return
	}
	n := copy(current.device[:], adapter)
	current.deviceSize.Store(uint32(n))
}

func CloseWindow() {
	if runtime.GOOS == "windows" && current != nil {
		current.owner.Store(0)
	}
}

type Scope struct {
	lane     Lane
	previous Stage
}

func (l Lane) Mark(s Stage) {
	if runtime.GOOS == "windows" && current != nil {
		p := &current.stages[l]
		p.Store((p.Load()>>8+1)<<8 | uint64(s))
	}
}

func (l Lane) Enter(s Stage) Scope {
	if runtime.GOOS != "windows" || current == nil {
		return Scope{}
	}
	before := Stage(current.stages[l].Load())
	l.Mark(s)
	return Scope{l, before}
}

func (s Scope) Leave() {
	s.lane.Mark(s.previous)
}

func Iterated() {
	if runtime.GOOS == "windows" && current != nil {
		current.iterations.Add(1)
	}
}

func Polled() {
	if runtime.GOOS == "windows" && current != nil {
		current.polls.Add(1)
	}
}

func Turn(turn int) {
	if runtime.GOOS == "windows" && current != nil && turn >= 0 {
		current.turn.Store(uint64(turn) + 1)
	}
}

func GamePhase(phase string) {
	if runtime.GOOS != "windows" || current == nil {
		return
	}
	switch phase {
	case "sdk_input_batch":
		Simulation.Mark(InputBatch)
	case "sdk_loop_prepare":
		Simulation.Mark(Prepare)
	case "sdk_resolution":
		Simulation.Mark(Resolution)
	case "sdk_screen_tick":
		Simulation.Mark(Interface)
	case "sdk_plot_regions":
		Simulation.Mark(PlotRegions)
	case "sdk_timer_messages":
		Simulation.Mark(Dispatch)
	case "sdk_game_tick":
		Simulation.Mark(GameTick)
	default:
		Simulation.Mark(Other)
	}
}
