//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "transport.h"
#include "popup.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type applicationMessage interface {
	execute(gamecore.Provider) error
}

type localMessage struct {
	sdk                     unsafe.Pointer
	sdkType                 int32
	app                     applicationMessage
	move                    *MoveResult
	key                     *KeyAction
	processedPlayer, sender int32
}

type localTransport struct {
	key          *KeyAction
	inputBatch   bool
	move         *MoveResult
	combatFocus  bool
	pending      []localMessage
	deferred     []localMessage
	draining     bool
	turnRequests uint64
}

func (i *InputState) SetUIFocus(focused bool) { i.focused.Store(focused) }

func (h *services) localGameActive() bool {
	return h.coldUpdateReady() || (h.mapScript != nil && h.mapScript.gameStartReported)
}

//export x5_sp_game_active
func x5_sp_game_active(token C.uintptr_t) C.int {
	h := mapOwner(token)
	return truth(h != nil && h.localGameActive())
}

func (h *services) navigationBlocked(city, widget bool) bool {
	if city || widget || h.transport.combatFocus || h.nonpassingScreens != nil && h.nonpassingScreens() {
		return true
	}
	if h.diploScreen != nil {
		d := h.diploScreen.latest.Load()
		return d != nil && d.open
	}
	return false
}

//export x5_sp_input_focus
func x5_sp_input_focus(token C.uintptr_t, operation, value C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	city := h.cityScreen
	widget := h.hasOpenForm() || (h.input != nil && h.input.focused.Load())
	switch operation {
	case C.X5_FOCUS:
		return truth(h.navigationBlocked(city, widget))
	case C.X5_WIDGET_FOCUS:
		return truth(widget)
	case C.X5_CITY_SCREEN:
		return truth(city)
	case C.X5_COMBAT_GET:
		return truth(h.transport.combatFocus)
	case C.X5_COMBAT_SET:
		h.setCombatFocus(value != 0)
	}
	return 0
}

func (h *services) setCombatFocus(focus bool) {
	if focus != h.transport.combatFocus {
		h.transport.combatFocus = focus
		h.setDirty(4, true)
		h.setDirty(20, true)
		if !focus && h.mainCamera != nil {

			look, _, err := h.mainCamera.MainCameraDestination()
			if err != nil {
				h.fail(err)
			} else if look == presentation.CameraLookBattleZoom {
				h.releaseBattleCamera()
			}
		}
	}
}

//export x5_go_keep_message_v2
func x5_go_keep_message_v2(token C.uintptr_t, message unsafe.Pointer, kind C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if message == nil || h.shuttingDown {
		h.fail(errors.New("invalid local SDK message outside its lifetime"))
		return 0
	}
	h.transport.enqueue(localMessage{sdk: message, sdkType: int32(kind)})
	if kind == 36 {
		h.transport.turnRequests++
	}
	return 1
}

func (q *localTransport) enqueue(item localMessage) {
	item.move, item.key = q.move, q.key
	q.pending = append(q.pending, item)
}

func WithWorldInputBatch(p gamecore.Provider, input func() error) (int, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	q := &h.transport
	if q.inputBatch || q.draining {
		return 0, errors.New("nested world input batch")
	}
	prior := len(q.pending)
	q.inputBatch = true
	defer func() { q.inputBatch = false }()
	if err := input(); err != nil {

		discard := q.pending[prior:]
		q.pending = q.pending[:prior:prior]
		for i, item := range discard {
			_, releaseErr := q.deliver(p, item, false)
			err = errors.Join(err, releaseErr)
			discard[i] = localMessage{}
		}
		return 0, err
	}
	return q.consume(p, true)
}

func (h *services) finishInput(p gamecore.Provider) error {
	if h.transport.inputBatch {
		return nil
	}
	_, err := DrainMessages(p)
	return err
}

func (q *localTransport) deliver(p gamecore.Provider, item localMessage, execute bool) (bool, error) {
	var f C.x5_failure
	ok := C.int(1)
	if execute && item.key != nil {
		q.key = item.key
		defer func() { q.key = nil }()
	}
	if execute && item.move != nil {
		h := activeClient.Load().host
		q.move = item.move
		h.triggerCapture = &item.move.Effects
		defer func() { q.move, h.triggerCapture = nil, nil }()
	}
	if item.sdk != nil {
		ok = C.x5_sp_execute(item.sdk, p.Base, truth(execute), &f)
	} else if item.app != nil {
		if execute {
			if err := item.app.execute(p); err != nil {
				return false, err
			}
		}
	} else if execute {
		ok = C.x5_receive_popup_processed(p.Handle, p.Base, C.int32_t(item.processedPlayer), &f)
	}
	if ok == 0 {
		bridge := errors.New(C.GoString(&f.text[0]))

		if execute {
			if cause := Check(p); cause != nil {
				return false, errors.Join(cause, bridge)
			}
		}
		return false, bridge
	}
	if !execute {
		return true, nil
	}
	if err := Check(p); err != nil {
		return true, err
	}
	if item.key != nil {
		item.key.Messages++
	}
	if item.move != nil {
		item.move.Messages++
		return true, item.move.observePosition(p)
	}
	return true, nil
}

func (q *localTransport) consume(p gamecore.Provider, execute bool) (int, error) {
	if q.draining {
		return 0, errors.New("recursive local message drain")
	}
	q.draining = true
	defer func() { q.draining = false }()
	count := 0
	if !execute {

		q.pending = append(q.pending, q.deferred...)
		q.deferred = nil
	}
	for len(q.pending) != 0 {
		item := q.pending[0]
		if execute && !item.receivesWhilePaused() {
			paused, err := gamePaused(p)
			if err != nil {
				return count, err
			}
			if paused {
				q.deferred = append(q.deferred, item)
				q.pending[0] = localMessage{}
				q.pending = q.pending[1:]
				continue
			}
		}
		q.pending[0] = localMessage{}
		q.pending = q.pending[1:]
		delivered, err := q.deliver(p, item, execute)
		if delivered {
			count++
		}
		if err != nil {
			return count, err
		}
	}
	q.pending = nil
	return count, nil
}

func DrainMessages(p gamecore.Provider) (int, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if h.transport.inputBatch {
		return 0, errors.New("SDK receive requested during input dispatch")
	}
	return h.transport.consume(p, true)
}

func SendTurnComplete(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if !h.coldUpdateReady() && (h.mapScript == nil || !h.mapScript.gameStartReported) {
		return errors.New("turn completion requires a live game")
	}
	sent := h.transport.turnRequests
	var f C.x5_failure
	if C.x5_sp_complete(p.Handle, p.Base, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err = Check(p); err != nil {
		return err
	}
	if h.transport.turnRequests == sent {
		return errors.New("turn completion declined by the SDK or its active application")
	}
	return nil
}

func QueueDiplomacyProcessed(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	player, _, err := dealSeat(p)
	if err != nil {
		return err
	}
	h.transport.enqueue(localMessage{app: diplomacyProcessed(player)})
	return nil
}

type diplomacyProcessed int32

func (player diplomacyProcessed) execute(p gamecore.Provider) error {
	if player == -1 {
		return nil
	}
	var f C.x5_failure
	if C.x5_receive_diplomacy_processed_v1(p.Handle, p.Base, C.int32_t(player), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}
