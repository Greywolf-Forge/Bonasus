//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "hud.h"
*/
import "C"

import (
	"errors"
	"math"
	"slices"
	"sync"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type TurnLog struct {
	mu              sync.Mutex
	placement       logPlacement
	dirty           map[int]bool
	visible         bool
	requestedTarget int
	pendingShow     bool
	revision        uint64
}

func (l *TurnLog) Visible() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.visible
}
func (l *TurnLog) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.visible, l.pendingShow = false, false
}

func (l *TurnLog) resetPresentation() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.visible, l.dirty = false, nil
	l.pendingShow = false
	l.placement.live = gfc.Rect{}
	l.revision++
}

func (l *TurnLog) PresentationRevision() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.revision
}

func (l *TurnLog) show(target int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.visible, l.pendingShow, l.requestedTarget = true, true, target
}

func (l *TurnLog) TakeShowRequest() (int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ok := l.pendingShow
	l.pendingShow = false
	return l.requestedTarget, ok
}
func (l *TurnLog) toggle() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.visible = !l.visible
	l.pendingShow = false
}
func (l *TurnLog) mark(id int) {
	l.mu.Lock()
	if l.dirty == nil {
		l.dirty = make(map[int]bool)
	}
	l.dirty[id] = true
	l.mu.Unlock()
}
func (l *TurnLog) TakeDirty() []int {
	l.mu.Lock()
	pending := l.dirty
	l.dirty = nil
	l.mu.Unlock()
	ids := make([]int, 0, len(pending))
	for id := range pending {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
func WithWorldHUD(p gamecore.Provider, log *TurnLog, publish func(*string), run func() error) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if log == nil || run == nil || h.hud.log != nil {
		return errors.New("invalid or already attached turn log")
	}
	h.hud.log, h.hud.publish = log, publish
	defer func() {
		h.hud.log, h.hud.publish = nil, nil
		log.Close()
	}()
	return run()
}

func ReadTurnLog(p gamecore.Provider, player int) ([]HUDMessage, error) {
	entries, e := readLogEntries(p, player)
	if e != nil {
		return nil, e
	}
	out := make([]HUDMessage, len(entries))
	for i, entry := range entries {
		out[i] = entry.HUDMessage
	}
	return out, nil
}

type TurnLogEntry struct {
	HUDMessage
	Sender, Target int
}

func readLogEntries(p gamecore.Provider, player int) ([]TurnLogEntry, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if player < 0 || player > math.MaxInt32 {
		return nil, errors.New("invalid turn log player")
	}
	var v C.x5_turn_log
	var f C.x5_failure
	if C.x5_turn_log_v2(p.Handle, p.Base, C.int(player), &v, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_release_turn_log(v.rows)
	if uint64(v.count) > math.MaxInt {
		return nil, errors.New("SDK turn log exceeds addressable memory")
	}
	rows := unsafe.Slice(v.rows, int(v.count))
	result := make([]TurnLogEntry, len(rows))
	for i := range rows {
		result[i].Sender = int(rows[i].sender)
		result[i].Target = int(rows[i].target)
		result[i].HUDMessage, e = h.decodeHUD(&rows[i].message)
		if e != nil {
			return nil, e
		}
	}
	return result, Check(p)
}
