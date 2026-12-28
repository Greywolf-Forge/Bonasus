//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

func (b *cityBillboardRuntime) retireTextWrappers() error {
	if b == nil || !b.constructed {
		return errors.New("City text terminal lacks its completed Billboard owner")
	}
	if b.textCall != nil && (b.textCall.pendingGFC != nil || b.textCall.pendingBitmap != nil) {
		return errors.New("City text terminal retains an unreturned text caller")
	}

	slots := [...]struct {
		bitmap **gfc.FFontText
		vector **gfc.GFCText
	}{
		{bitmap: &b.nameText},
		{vector: &b.nameGFC},
		{bitmap: &b.iconsText},
		{bitmap: &b.populationText},
		{bitmap: &b.productionText},
		{vector: &b.productionGFC},
	}
	for int(b.terminalPhase) < len(slots) {
		slot := slots[b.terminalPhase]
		if slot.bitmap != nil && *slot.bitmap != nil {
			if err := (*slot.bitmap).Destroy(); err != nil {
				return err
			}
			*slot.bitmap = nil
		}
		if slot.vector != nil && *slot.vector != nil {
			if err := (*slot.vector).Destroy(); err != nil {
				return err
			}
			*slot.vector = nil
		}
		b.terminalPhase++
	}
	return nil
}

func (h *services) retireCityBillboard(b *cityBillboardRuntime) (err error) {
	if h == nil || b == nil || !b.constructed {
		return errors.New("City Billboard terminal lacks its physical owner/list")
	}
	if b.retired {
		return nil
	}
	defer func() {
		if err != nil {
			b.fail(err)
		}
	}()

	if b.terminalPhase == 0 && (!b.model.argument.Borrow().IsNull() ||
		!b.model.constructorLocal.Borrow().IsNull() ||
		(b.meterColors != nil && b.meterColors.token != nil) ||
		(b.textCall != nil && b.textCall.byteSource != nil) || b.textureCall != nil) {
		return &nap.UnsupportedCurrent{Operation: "City Billboard terminal retains stopped Setup caller locals"}
	}
	if err = b.retireTextWrappers(); err != nil {
		return err
	}
	if b.terminalPhase == 6 {

		for at, member := range h.cityBillboards {
			if member == b {
				copy(h.cityBillboards[at:], h.cityBillboards[at+1:])
				h.cityBillboards = h.cityBillboards[:len(h.cityBillboards)-1]
				break
			}
		}
		b.terminalPhase = 7
	}

	members := [...]*nap.CurrentAVSlot{
		&b.base,
		&b.glow,
		&b.productionSymbol,
		&b.billboard,
		&b.transform,
	}
	for b.terminalPhase >= 7 && b.terminalPhase < 12 {
		if err = members[b.terminalPhase-7].Clear(); err != nil {
			return err
		}
		b.terminalPhase++
	}
	if b.terminalPhase == 12 {
		if err = b.production.close(); err != nil {
			return err
		}
		b.terminalPhase = 13
	}
	if b.terminalPhase == 13 {
		if err = b.food.close(); err != nil {
			return err
		}
		b.terminalPhase = 14
	}
	if b.terminalPhase == 14 {
		if err = b.artwork.Clear(); err != nil {
			return err
		}
		b.terminalPhase = 15
	}
	if err = h.retireBillboardCommon(b); err != nil {
		return err
	}
	b.retired = true
	return nil
}
