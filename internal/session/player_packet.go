//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "player_packet.h"
#include "setup.h"
*/
import "C"

import (
	"errors"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type playerPacket struct {
	fields C.x5_player_fields_v1
	wide   []C.x5_wide
	narrow []C.char
}

func playerPacketSeat(p gamecore.Provider, id C.int32_t) (bool, error) {
	var caps [3]C.int32_t
	var f C.x5_failure
	if C.x5_setup_capacity_v1(p.Handle, p.Base, &caps[0], &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	return id >= 0 && id < caps[0], nil
}

func capturePlayerPacket(p gamecore.Provider, id C.int32_t) (*playerPacket, error) {
	if e := Check(p); e != nil {
		return nil, e
	}
	ok, e := playerPacketSeat(p, id)
	if e != nil || !ok {
		return nil, e
	}
	m := new(playerPacket)
	var f C.x5_failure
	var view C.x5_player_view_v1

	var fields C.x5_player_fields_v1
	if C.x5_player_packet_read_v1(p.Handle, p.Base, id, &fields, &view, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	m.fields = fields
	for k, n := range fields.wide {
		m.wide = append(m.wide, unsafe.Slice(view.wide[k], n)...)
	}
	for k, n := range fields.narrow {
		m.narrow = append(m.narrow, unsafe.Slice(view.narrow[k], n)...)
	}
	return m, Check(p)
}

//export x5_send_player_info_v1
func x5_send_player_info_v1(token C.uintptr_t, id C.int32_t) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	if h.shuttingDown {
		h.fail(errors.New("player info during SDK shutdown"))
		return
	}
	m, err := capturePlayerPacket(activeClient.Load().provider, id)
	if err != nil {
		h.fail(err)
		return
	}
	if m != nil {
		h.transport.enqueue(localMessage{app: m})
	}
}

func (m *playerPacket) execute(p gamecore.Provider) error {
	fields := m.fields
	ok, err := playerPacketSeat(p, fields.player)
	if err != nil || !ok {
		return err
	}
	var f C.x5_failure
	var name *C.x5_wide
	var n C.size_t
	var status, closed, score C.int32_t
	if C.x5_player_packet_before_v1(p.Handle, p.Base, fields.player, &name, &n, &status, &closed, &score, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err = Check(p); err != nil {
		return err
	}
	changed := !slices.Equal(unsafe.Slice(name, n), m.wide[:fields.wide[0]])
	if C.x5_player_packet_write_v1(p.Handle, p.Base, &fields, unsafe.SliceData(m.wide), C.size_t(len(m.wide)), unsafe.SliceData(m.narrow), C.size_t(len(m.narrow)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err = Check(p); err != nil {
		return err
	}

	if status != fields.status && (status == closed || fields.status == closed) {

		return errors.New("player info crossed a lobby slot transition in local play")
	}
	h := activeClient.Load().host
	if changed && h.localGameActive() {
		h.setDirty(int32(score), true)
	}
	return nil
}
