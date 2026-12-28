//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/window"
)

type hudDrawState struct {
	Turn                     int
	Local                    bool
	TimeText, ResearchText   string
	TimeShown, ResearchShown bool
}

type hudDrawSample struct {
	hudDrawState
	WorldRevision, HUDRevision         uint64
	Begun, CompletedAtBegin, Completed uint64
}

type hudDrawTrace struct {
	last    hudDrawSample
	follow  bool
	pending []hudDrawSample
}

func (t *hudDrawTrace) begin(draw window.DrawProgress, frame *gfc.Frame, turn int, local bool, worldRevision uint64) {
	if frame == nil || draw.Begun <= draw.Completed {
		return
	}
	v := hudDrawSample{WorldRevision: worldRevision, Begun: draw.Begun, CompletedAtBegin: draw.Completed, HUDRevision: frame.Revision()}
	v.Turn, v.Local = turn, local
	v.TimeText, v.TimeShown = frame.MainRootText("TimeText")
	v.ResearchText, v.ResearchShown = frame.MainRootText("ResearchText")

	if t.last.Begun == 0 || t.last.Turn != turn {
		t.follow = true
	} else if t.follow && t.last.HUDRevision != v.HUDRevision {
		t.follow = false
	} else if t.last.hudDrawState == v.hudDrawState {
		return
	}
	t.pending = append(t.pending, v)
	t.last = v
}

func (t *hudDrawTrace) completed(epoch uint64, emit func(hudDrawSample)) {
	n := 0
	for _, v := range t.pending {
		if v.Begun > epoch {
			break
		}
		v.Completed = epoch
		emit(v)
		n++
	}
	if n > 0 {
		kept := copy(t.pending, t.pending[n:])
		clear(t.pending[kept:])
		t.pending = t.pending[:kept]
	}
}

func (t *hudDrawTrace) report(w *window.Window) {
	if len(t.pending) == 0 {
		return
	}
	progress, err := w.DrawProgress()
	if err != nil {
		fmt.Fprintf(os.Stderr, "HUD draw observation unavailable %v\n", err)
		return
	}
	t.completed(progress.Completed, func(v hudDrawSample) {
		data, err := json.Marshal(v)
		if err != nil {
			fmt.Fprintf(os.Stderr, "HUD draw observation unavailable %v\n", err)
			return
		}
		fmt.Fprintf(os.Stderr, "Drawn HUD captions %s\n", data)
	})
}

func (t *hudDrawTrace) reportUnknown() {
	for _, v := range t.pending {
		fmt.Fprintf(os.Stderr, "HUD draw completion UNKNOWN begun=%d world=%d hud=%d turn=%d\n", v.Begun, v.WorldRevision, v.HUDRevision, v.Turn)
	}
}
