//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "setup_random.h"
#include "setup.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type setupRandom struct {
	provider gamecore.Provider
	seed     C.uint32_t
}

func (r *setupRandom) draws(n int, bound uint16, label string) ([]uint16, error) {
	values := make([]uint16, n)
	s := C.CString(label)
	defer C.free(unsafe.Pointer(s))
	var f C.x5_failure
	if C.x5_setup_draw_v1(r.provider.Handle, r.provider.Base, &r.seed, C.uint16_t(bound), s, (*C.uint16_t)(unsafe.Pointer(unsafe.SliceData(values))), C.size_t(n), &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	return values, Check(r.provider)
}

func (r *setupRandom) best(candidates []int, label string) (int, error) {
	if len(candidates) == 0 {
		return -1, nil
	}
	draws, e := r.draws(len(candidates), 10000, label)
	if e != nil {
		return -1, e
	}
	best := 0
	for i, x := range draws {
		if x > draws[best] {
			best = i
		}
	}
	return candidates[best], nil
}
func (r *setupRandom) any(n int, label string) (int, error) {
	if n == 0 {
		return -1, fmt.Errorf("%s has no candidates in the active SDK", label)
	}

	x, e := r.draws(1, uint16(n), label)
	if e != nil {
		return -1, e
	}
	return int(x[0]), nil
}
func reserveFree(candidates []int, selected map[int]bool) []int {
	free := make([]int, 0, len(candidates))
	for _, v := range candidates {
		if !selected[v] {
			free = append(free, v)
		}
	}
	return free
}

func resolveRandomSeats(p gamecore.Provider, cat setupCatalog, seats []Seat, seed uint32, anyLeader bool) ([]Seat, map[int]bool, error) {
	if !slices.ContainsFunc(seats, func(s Seat) bool { return s.Civilization == "" || s.Leader == "" }) {
		return seats, nil, nil
	}
	work := slices.Clone(seats)
	order := make([]int, len(work))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return work[order[i]].Slot < work[order[j]].Slot })
	civs, leaders := cat[int(C.X5_CIV)], cat[int(C.X5_LEADER)]
	if len(leaders.names) == 0 {
		return nil, nil, errors.New("no SDK leaders")
	}
	human, computer := []int{}, []int{}
	var d C.x5_failure
	var cap [4]C.int32_t
	capabilities := func(c, l int) error {
		if C.x5_setup_civ_v1(p.Handle, p.Base, C.int32_t(c), C.int32_t(l), &cap[0], &d) == 0 {
			return errors.New(C.GoString(&d.text[0]))
		}
		return nil
	}
	for ci := range civs.names {
		if err := capabilities(ci, 0); err != nil {
			return nil, nil, err
		}
		if cap[0] != 0 {
			human = append(human, ci)
		}
		if cap[1] != 0 {
			computer = append(computer, ci)
		}
	}
	takenCiv, takenLeader := map[int]bool{}, map[int]bool{}
	for i, s := range work {
		if s.Civilization == "" && !anyLeader {
			work[i].Leader = ""
		}
		if s.Civilization != "" {
			ci, e := civs.resolve(s.Civilization, false)
			if e != nil {
				return nil, nil, e
			}
			takenCiv[int(ci)] = true
		}
		if work[i].Leader != "" {
			li, e := leaders.resolve(work[i].Leader, false)
			if e != nil {
				return nil, nil, e
			}
			takenLeader[int(li)] = true
		}
	}
	rng := setupRandom{p, C.uint32_t(seed)}
	for _, i := range order {
		s := &work[i]
		if s.Civilization != "" {
			continue
		}
		choices := computer
		if s.Human {
			choices = human
		}
		pick, e := rng.best(reserveFree(choices, takenCiv), "Choosing Civ")
		if e != nil {
			return nil, nil, e
		}
		if pick < 0 {
			j, e := rng.any(len(choices), "Choosing Civ")
			if e != nil {
				return nil, nil, e
			}
			pick = choices[j]
		}
		s.Civilization = civs.names[pick]
		takenCiv[pick] = true
	}
	barbarian := -1
	if anyLeader {
		b, e := getDefineInt(p, "BARBARIAN_LEADER")
		if e != nil {
			return nil, nil, e
		}
		barbarian = int(b)
	}
	var fallback map[int]bool
	for _, i := range order {
		s := &work[i]
		if s.Leader != "" {
			continue
		}
		ci := civs.indexes[s.Civilization]
		var options []int
		for li := range leaders.names {
			if e := capabilities(ci, li); e != nil {
				return nil, nil, e
			}
			if cap[2] != 0 || anyLeader && li != barbarian {
				options = append(options, li)
			}
		}
		candidates := reserveFree(options, takenLeader)
		if len(candidates) == 0 {
			candidates = options
		}
		pick, e := rng.best(candidates, "Choosing Leader")
		if e != nil {
			return nil, nil, e
		}
		if pick < 0 {
			pick, e = rng.any(len(leaders.names), "Choosing Leader")
			if e != nil {
				return nil, nil, e
			}
			if fallback == nil {
				fallback = map[int]bool{}
			}
			fallback[s.Slot] = true
		}
		s.Leader = leaders.names[pick]
		takenLeader[pick] = true
	}
	return work, fallback, nil
}
