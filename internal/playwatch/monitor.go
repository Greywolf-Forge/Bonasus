// SPDX-License-Identifier: MIT

package playwatch

import "time"

var stageNames = [stageCount]string{
	Studio: "intro.studio", Intro: "intro.game", MainMenu: "menu.main", MenuTask: "menu.work",
	MenuScene: "menu.scene", MenuChoice: "menu.choice", Advance: "window.advance",
	Movie: "video.advance", Controls: "window.controls",
	Idle: "idle", Open: "window.open", Setup: "window.setup", Menu: "menu",
	Loading: "loading", World: "world", Closing: "window.close",
	Poll: "godot.process_events", Iteration: "godot.iteration", Shaders: "godot.shaders",
	Geometry: "geometry", Textures: "textures", ScreenDraw: "draw",
	Bootstrap: "sdk.bootstrap", NewGame: "game.create", Restore: "game.restore",
	Update: "gamecore.update", Interface: "python.interface", SaveManual: "save.manual",
	SaveAuto: "save.auto", ReadSave: "save.read", SaveWrite: "save.write",
	Dispatch: "gamecore.messages", FrameWait: "frame.wait",
	FramePending: "frame.pending", FrameBlocked: "frame.blocked", FrameApply: "frame.apply",
	InputBatch: "sdk.input", Prepare: "sdk.prepare", Resolution: "sdk.resolution", PlotRegions: "sdk.plot_regions", GameTick: "sdk.tick", Other: "sdk.other",
}

func name(v uint64) string {
	if n := Stage(v); n < stageCount {
		return stageNames[n]
	}
	return "unknown"
}

type windowStatus struct {
	Visible int `json:"visible"`
	Hung    int `json:"hung"`
}

type sample struct {
	Win32      *windowStatus `json:"win32,omitempty"`
	Thread     uint32        `json:"thread"`
	Renderer   string        `json:"renderer"`
	Screen     string        `json:"screen"`
	Display    string        `json:"display"`
	Simulation string        `json:"simulation"`
	File       string        `json:"file"`
	Turn       *int          `json:"turn,omitempty"`
	Iterations uint64        `json:"iterations"`
	Polls      uint64        `json:"polls"`
	raw        [laneCount]uint64
}

func (r *record) read() sample {
	owner := r.owner.Load()
	x := sample{Thread: uint32(owner), Renderer: "opengl", Iterations: r.iterations.Load(), Polls: r.polls.Load()}
	if owner>>32 != 0 {
		x.Renderer = "vulkan"
	}
	for i := range x.raw {
		x.raw[i] = r.stages[i].Load()
	}
	x.Screen, x.Display = name(x.raw[Screen]), name(x.raw[Display])
	x.Simulation, x.File = name(x.raw[Simulation]), name(x.raw[File])
	if turn := r.turn.Load(); turn != 0 {
		n := int(turn - 1)
		x.Turn = &n
	}
	return x
}

type event struct {
	Type            string  `json:"Type"`
	Time            string  `json:"utc"`
	PID             int     `json:"pid"`
	Channel         string  `json:"channel"`
	Status          string  `json:"event"`
	Elapsed         int64   `json:"observed_ms"`
	Adapter         string  `json:"adapter,omitempty"`
	Wine            bool    `json:"wine,omitempty"`
	ProcessMS       *int64  `json:"process_cpu_ms,omitempty"`
	ThreadMS        *int64  `json:"window_cpu_ms,omitempty"`
	CPUInconsistent bool    `json:"cpu_times_inconsistent,omitempty"`
	GUIFlags        *uint32 `json:"gui_flags,omitempty"`
	sample
}

var intervals = [...]time.Duration{5 * time.Second, 15 * time.Second, time.Minute, 5 * time.Minute}

type episode struct {
	since   time.Time
	reports int
}

type monitor struct {
	last         sample
	delays       [3]episode
	unresponsive episode
}

func (m *monitor) observe(now time.Time, x sample, ended bool, emit func(event)) {
	old := m.last
	m.last = x
	m.observeWindows(now, old, x, ended, emit)
	checks := [...]struct {
		label            string
		enabled, changed bool
	}{
		{"window", true, x.Iterations != old.Iterations || x.Polls != old.Polls},
		{"simulation", Stage(x.raw[Simulation]) != Idle, x.raw[Simulation] != old.raw[Simulation]},
		{"file", Stage(x.raw[File]) != Idle, x.raw[File] != old.raw[File]},
	}
	for i, check := range checks {
		e := &m.delays[i]
		active := x.Thread != 0 && check.enabled && !ended
		reset := !active || old.Thread != x.Thread || check.changed
		if reset && e.reports > 0 {
			kind := "progress"
			if ended {
				kind = "process-exit"
			} else if x.Thread == 0 {
				kind = "window-closed"
			}
			final := old
			if kind == "progress" {
				final = x
			}
			emit(event{Channel: check.label, Status: kind, Elapsed: now.Sub(e.since).Milliseconds(), sample: final})
		}
		if reset {
			*e = episode{}
		}
		if !active {
			continue
		}
		first := e.reports == 0
		if e.due(now, intervals[:]) {
			kind := "delay"
			if !first {
				kind = "still-waiting"
			}
			emit(event{Channel: check.label, Status: kind, Elapsed: now.Sub(e.since).Milliseconds(), sample: x})
		}
	}
}

func (e *episode) due(now time.Time, thresholds []time.Duration) bool {
	if e.since.IsZero() {
		e.since = now
	}
	elapsed := now.Sub(e.since)
	before := e.reports
	for e.reports < len(thresholds) && elapsed >= thresholds[e.reports] {
		e.reports++
	}
	return before != e.reports
}

func (m *monitor) observeWindows(now time.Time, old, x sample, ended bool, emit func(event)) {
	e := &m.unresponsive
	active := !ended && x.Thread != 0 && x.Win32 != nil && x.Win32.Hung > 0
	if !active || x.Thread != old.Thread {
		if e.reports != 0 {
			kind, final := "window-unavailable", old
			switch {
			case ended:
				kind = "process-exit"
			case x.Thread == 0 || x.Thread != old.Thread:
				kind = "window-closed"
			case x.Win32 != nil && x.Win32.Visible > 0:
				kind, final = "responsive", x
			}
			emit(event{Channel: "win32", Status: kind, Elapsed: now.Sub(e.since).Milliseconds(), sample: final})
		}
		*e = episode{}
	}
	if active {
		thresholds := [...]time.Duration{time.Second, 5 * time.Second, 15 * time.Second, time.Minute, 5 * time.Minute}
		first := e.reports == 0
		if e.due(now, thresholds[:]) {
			kind := "still-unresponsive"
			if first {
				kind = "unresponsive"
			}
			emit(event{Channel: "win32", Status: kind, Elapsed: now.Sub(e.since).Milliseconds(), sample: x})
		}
	}
}
