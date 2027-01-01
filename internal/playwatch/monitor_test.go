// SPDX-License-Identifier: MIT

package playwatch

import (
	"slices"
	"testing"
	"time"
)

func TestNoWindowOrAwaitingHumanDoesNotReport(t *testing.T) {
	var m monitor
	for i := range 18 {
		x := sample{}
		if i >= 3 {
			x.Thread = 19
			x.Iterations = uint64(i)
		}
		m.observe(time.Unix(int64(i)*10, 0), x, false, func(e event) { t.Fatalf("healthy %v", e) })
	}
	for i, s := range stageNames {
		if s == "" || name(uint64(i)) != s {
			t.Fatal(i, s)
		}
	}
}

func TestAStalledQueueIsIndependentOfTheSimulation(t *testing.T) {
	var m monitor
	var events []string
	var view record
	view.owner.Store(1<<32 | 32)
	view.turn.Store(42)
	view.stages[Display].Store(uint64(Iteration))
	for i := 0; i <= 320; i++ {
		view.stages[Simulation].Store(uint64(i)<<8 | uint64(Update))
		if i == 319 {
			view.polls.Add(1)
		}
		m.observe(time.Unix(int64(i), 0), view.read(), false, func(e event) {
			if e.Channel != "window" || e.Thread != 32 || e.Renderer != "vulkan" || e.Display != "godot.iteration" || e.Simulation != "gamecore.update" || e.Turn == nil || *e.Turn != 41 {
				t.Fatalf("incorrect evidence: %#v", e)
			}
			events = append(events, e.Status)
		})
	}
	if !slices.Equal(events, []string{"delay", "still-waiting", "still-waiting", "still-waiting", "progress"}) {
		t.Fatal(events)
	}
}

func TestFrameStagesDoNotCountAsWindowProgress(t *testing.T) {
	var m monitor
	var got []string
	var r record
	r.owner.Store(42)
	for i, stage := range []Stage{FrameWait, FramePending, FrameBlocked, FrameApply, FrameBlocked, FramePending, Poll} {
		r.stages[Display].Store(uint64(i)<<8 | uint64(stage))
		if stage == Poll {
			r.polls.Add(1)
		}
		m.observe(time.Unix(int64(i), 0), r.read(), false, func(e event) {
			got = append(got, e.Channel+"."+e.Status+" "+e.Display)
		})
	}
	if !slices.Equal(got, []string{"window.delay frame.pending", "window.progress godot.process_events"}) {
		t.Fatal(got)
	}
}

func TestSDKFileAndProcessExit(t *testing.T) {
	var m monitor
	var got []string
	var x sample
	x.Thread = 7
	x.raw[File] = uint64(SaveManual)
	x.raw[Simulation] = uint64(Dispatch)
	for i := range 20 {
		if i == 8 {
			x.raw[File] = uint64(SaveWrite)
		}
		if i == 14 {
			x.raw[File] = uint64(Idle)
		}
		x.Polls++
		m.observe(time.Unix(int64(i), 0), x, i == 19, func(e event) {
			got = append(got, e.Channel+"."+e.Status)
		})
	}
	want := []string{"simulation.delay", "file.delay", "file.progress", "file.delay", "file.progress", "simulation.still-waiting", "simulation.process-exit"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestStartupAndWindowClose(t *testing.T) {
	var m monitor
	var got []string
	for i := range 21 {
		var x sample
		if i > 0 && i < 7 {
			x.Thread = 1
		}
		m.observe(time.Unix(int64(i), 0), x, false, func(e event) { got = append(got, e.Status) })
	}
	if !slices.Equal(got, []string{"delay", "window-closed"}) {
		t.Fatal(got)
	}
}

func TestUnresponsiveWhileFramesAdvance(t *testing.T) {
	var m monitor
	var got []event
	for i := range 18 {
		x := sample{Thread: 99, Iterations: uint64(i * 30), Win32: &windowStatus{Visible: 2, Hung: 1}}
		if i == 1 || i == 17 {
			x.Win32.Hung = 0
		}
		m.observe(time.Unix(0, int64(i)*int64(time.Second/2)), x, false, func(e event) { got = append(got, e) })
	}
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	for i, want := range []string{"unresponsive", "still-unresponsive", "responsive"} {
		e := got[i]
		if e.Channel != "win32" || e.Status != want || e.Elapsed != []int64{1000, 5000, 7500}[i] || e.Iterations != []uint64{120, 360, 510}[i] {
			t.Fatalf("unexpected report %+v", e)
		}
	}
}

func TestWindowProbeLossIsNotRecovery(t *testing.T) {
	for _, tc := range []struct {
		status string
		window *windowStatus
		thread uint32
		ended  bool
	}{
		{"window-closed", nil, 0, false},
		{"window-closed", &windowStatus{Visible: 1, Hung: 1}, 8, false},
		{"window-unavailable", nil, 7, false},
		{"window-unavailable", &windowStatus{}, 7, false},
		{"process-exit", nil, 7, true},
	} {
		var m monitor
		var got []string
		x := sample{Thread: 7, Win32: &windowStatus{Visible: 1, Hung: 1}}
		for i := range 3 {
			if i == 2 {
				x.Thread, x.Win32 = tc.thread, tc.window
			}
			m.observe(time.Unix(int64(i), 0), x, i == 2 && tc.ended, func(e event) {
				if e.Thread != 7 || e.Win32 == nil || e.Win32.Hung != 1 {
					t.Fatalf("unrelated window %+v", e)
				}
				got = append(got, e.Status)
			})
		}
		if !slices.Equal(got, []string{"unresponsive", tc.status}) {
			t.Fatalf("%+v: %v", tc, got)
		}
	}
}

func TestStalledWindowAndWin32ReportIndependently(t *testing.T) {
	var m monitor
	var got []string
	for i := range 7 {
		x := sample{Thread: 12, Win32: &windowStatus{Visible: 1, Hung: 1}}
		m.observe(time.Unix(int64(i), 0), x, i == 6, func(e event) { got = append(got, e.Channel+"."+e.Status) })
	}
	want := []string{"win32.unresponsive", "win32.still-unresponsive", "window.delay", "win32.process-exit", "window.process-exit"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
