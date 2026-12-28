//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "setup.h"
#include "setup_random.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/gamecore"
)

func resolveWorldSettings(p gamecore.Provider, cat setupCatalog, selected WorldSettings, rng *setupRandom, seats []Seat, maxSlots int) (WorldSettings, []Seat, error) {
	out := selected
	fields := []struct {
		family int
		value  *int32
		label  string
	}{
		{C.X5_WORLD, &out.World, "Choosing world size at random"},
		{C.X5_CLIMATE, &out.Climate, "Choosing climate at random"},
		{C.X5_SEA, &out.SeaLevel, "Choosing sea level at random"},
	}
	for _, field := range fields {
		count := len(cat[field.family].names)
		if count == 0 || *field.value < -1 || int64(*field.value) >= int64(count) {
			return out, nil, fmt.Errorf("WorldSettings family %d selection %d outside SDK inventory %d", field.family, *field.value, count)
		}
	}
	for i, field := range fields {
		if *field.value != -1 {
			continue
		}
		value, err := rng.any(len(cat[field.family].names), field.label)
		if err != nil {
			return out, nil, err
		}
		*field.value = int32(value)
		if i == 0 {
			seats, err = followRandomWorldSeats(p, out.World, seats, maxSlots)
			if err != nil {
				return out, nil, err
			}
		}
	}
	return out, seats, nil
}

func followRandomWorldSeats(p gamecore.Provider, world int32, seats []Seat, maxSlots int) ([]Seat, error) {
	for _, seat := range seats {
		if !seat.Human {
			return seats, nil
		}
	}
	var count C.int32_t
	var failure C.x5_failure
	if C.x5_world_players_v1(p.Handle, p.Base, C.int32_t(world), &count, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return nil, err
	}
	if len(seats) >= int(count) {
		return seats, nil
	}
	work := slices.Clone(seats)
	occupied := make(map[int]bool, len(seats))
	for _, seat := range seats {
		occupied[seat.Slot] = true
	}
	for slot := 0; slot < maxSlots && len(work) < int(count); slot++ {
		if !occupied[slot] {
			work = append(work, Seat{Slot: slot})
		}
	}
	return work, nil
}
