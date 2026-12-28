//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "signs.h"
*/
import "C"

import (
	"errors"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type signMessage struct {
	world  MapSignRef
	value  MapSignValue
	remove bool
}

func mapSignOwner(p gamecore.Provider) (*services, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if h.shuttingDown {
		return nil, errors.New("Sign operation during SDK shutdown")
	}
	if err = h.signs.requireWorld(h.signs.world); err != nil {
		return nil, err
	}
	return h, nil
}

func canonicalSignPlot(p gamecore.Provider, x, y int32) (int32, int32, error) {
	var a, b C.int32_t
	var f C.x5_failure
	if C.x5_sign_plot_v1(p.Handle, p.Base, C.int32_t(x), C.int32_t(y), &a, &b, &f) == 0 {
		return 0, 0, errors.New(C.GoString(&f.text[0]))
	}
	return int32(a), int32(b), Check(p)
}

func AddMapSign(p gamecore.Provider, x, y, owner int32, caption []uint16) error {
	h, err := mapSignOwner(p)
	if err != nil {
		return err
	}
	x, y, err = canonicalSignPlot(p, x, y)
	if err != nil {
		return err
	}
	h.enqueueSign(MapSignValue{X: x, Y: y, Owner: owner, Caption: caption}, false)
	return nil
}

func RemoveMapSign(p gamecore.Provider, x, y, owner int32) error {
	h, err := mapSignOwner(p)
	if err != nil {
		return err
	}
	x, y, err = canonicalSignPlot(p, x, y)
	if err != nil {
		return err
	}
	h.enqueueSign(MapSignValue{X: x, Y: y, Owner: owner}, true)
	return nil
}

func (h *services) enqueueSign(value MapSignValue, remove bool) {
	value.Caption = slices.Clone(value.Caption)
	h.transport.enqueue(localMessage{app: signMessage{world: h.signs.world, value: value, remove: remove}})
}

func (m signMessage) execute(p gamecore.Provider) error {
	h, err := mapSignOwner(p)
	if err != nil {
		return err
	}
	if err = h.signs.requireWorld(m.world); err != nil {
		return err
	}
	if m.remove {
		_, err = h.signs.remove(m.world, m.value.X, m.value.Y, m.value.Owner)
	} else {
		_, _, err = h.signs.ordinaryAdd(m.world, m.value, func(r *mapSignRecord) error {
			r.query = signGraphQueries{host: h, provider: p, world: r.ref, owner: r.value.Owner}
			if err := r.query.bindPlot(r.value.X, r.value.Y); err != nil {
				return err
			}
			return h.constructMapSign(r)
		})
	}
	return err
}

func MapSignCount(p gamecore.Provider) (int, error) {
	if err := Check(p); err != nil {
		return 0, err
	}
	s := &activeClient.Load().host.signs
	if err := s.requireIdle(); err != nil {
		return 0, err
	}
	return len(s.records), nil
}

func MapSignAt(p gamecore.Provider, index int) (MapSignRef, error) {
	h, err := mapSignOwner(p)
	if err != nil {
		return MapSignRef{}, err
	}
	return h.signs.at(index)
}

func ReadMapSign(p gamecore.Provider, ref MapSignRef) (MapSignValue, error) {
	h, err := mapSignOwner(p)
	if err != nil {
		return MapSignValue{}, err
	}
	return h.signs.read(ref)
}

func (h *services) restoreSigns(p gamecore.Provider, data []byte) error {
	if err := Check(p); err != nil {
		return err
	}
	rows, _, err := save.ReadSignBlock(data)
	if err != nil {
		return err
	}
	values := make([]MapSignValue, len(rows))
	queries := make([]signGraphQueries, len(rows))
	for i, row := range rows {
		x, y, err := canonicalSignPlot(p, row.X, row.Y)
		if err != nil {
			return err
		}
		values[i] = MapSignValue{X: x, Y: y, Owner: row.Owner, Caption: row.Caption}
		queries[i] = signGraphQueries{host: h, provider: p, world: h.signs.world, owner: row.Owner}
		if err := queries[i].bindPlot(x, y); err != nil {
			return err
		}
	}

	if err := h.signs.restore(h.signs.world, values); err != nil {
		return err
	}
	for i, r := range h.signs.records {
		queries[i].world = r.ref
		r.query = queries[i]
	}
	return nil
}

func (h *services) captureSigns(prior []byte) ([]byte, error) {
	values, err := h.signs.snapshot()
	if err != nil {
		return nil, err
	}
	rows := make([]save.MapSign, len(values))
	for i, v := range values {
		rows[i] = save.MapSign{X: v.X, Y: v.Y, Owner: v.Owner, Caption: v.Caption}
	}

	return save.ReplaceSignBlock(prior, rows)
}

func (h *services) landmarkBlocked(p gamecore.Provider, x, y int32) (bool, error) {
	if err := h.signs.requireIdle(); err != nil {
		return false, err
	}
	for _, row := range h.signs.records {
		if row == nil {
			return false, errors.New("Landmark lookup reached a NULL Sign slot")
		}
		if row.value.X != x || row.value.Y != y {
			continue
		}
		if row.value.Owner == -1 {

			q := signGraphQueries{host: h, provider: p, world: h.signs.world}
			if _, err := q.activePlayer(); err != nil {
				return false, err
			}
			return true, nil
		}
		var ownerTeam, activeTeam C.int32_t
		var f C.x5_failure
		if C.x5_sign_teams_v1(p.Handle, p.Base, C.int32_t(row.value.Owner), &ownerTeam, &activeTeam, &f) == 0 {
			return false, errors.New(C.GoString(&f.text[0]))
		}
		if err := Check(p); err != nil {
			return false, err
		}
		if ownerTeam == activeTeam {
			return true, nil
		}
	}
	return false, nil
}

func AddMapLandmark(p gamecore.Provider, x, y int32, caption []uint16) error {
	h, err := mapSignOwner(p)
	if err != nil {
		return err
	}
	x, y, err = canonicalSignPlot(p, x, y)
	if err != nil {
		return err
	}
	blocked, err := h.landmarkBlocked(p, x, y)
	if err != nil || blocked {
		return err
	}
	h.enqueueSign(MapSignValue{X: x, Y: y, Owner: -1, Caption: caption}, false)
	return nil
}

func signWideCaption(wide []uint32) ([]uint16, error) {
	out := make([]uint16, 0, len(wide))
	for _, c := range wide {
		if c == 0 {
			break
		}
		if c <= 0xffff {
			out = append(out, uint16(c))
			continue
		}
		if c > 0x10ffff {
			return nil, errors.New("SDK Sign caption exceeds Unicode representation")
		}
		c -= 0x10000
		out = append(out, uint16(0xd800+(c>>10)), uint16(0xdc00+(c&0x3ff)))
	}
	return out, nil
}

//export x5_engine_sign_landmark
func x5_engine_sign_landmark(token C.uintptr_t, x, y C.int32_t, wide *C.x5_wide, n C.size_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	units := make([]uint32, int(n))
	for i, u := range unsafe.Slice(wide, int(n)) {
		units[i] = uint32(u)
	}
	caption, err := signWideCaption(units)
	if err == nil {
		err = AddMapLandmark(activeClient.Load().provider, int32(x), int32(y), caption)
	}
	if err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

//export x5_engine_clear_signs
func x5_engine_clear_signs(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}

	if err := h.signs.clear(); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}
