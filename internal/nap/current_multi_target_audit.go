// SPDX-License-Identifier: MIT
package nap

import "math"

type CurrentMultiTargetAudit struct {
	Bindings    []CurrentMultiTargetBinding
	Controllers []CurrentMultiTargetState
	Inputs      []CurrentMultiInputState
	Namespaces  []CurrentCompactNamespaceAudit
	Data        []CurrentMultiDataState
	XYZ         []CurrentMultiXYZState
	CompactData []CurrentCompactDataAudit
	Bases       []CurrentCompactBasisAudit
}
type CurrentMultiTargetBinding struct{ Object, Controller int }
type CurrentMultiTargetState struct {
	Record            int
	Count             uint16
	Flags             uint16
	Parameters, Clock [4]uint32
	ClockKey          int
	ClockForced       bool
	Targets           []int
	Cells             []CurrentMultiTargetCellState
}
type CurrentMultiTargetCellState struct {
	Identity                                                int
	Flags, Count, Single                                    uint8
	Capacity                                                int
	High, Next                                              int8
	Last, Threshold, SingleTime, HighSum, NextSum, HighEase uint32
	CachedInput                                             int
	Slots                                                   []CurrentMultiTargetSlotState
}
type CurrentMultiTargetSlotState struct {
	Input, Namespace               int
	Record                         int32
	Weight, Normalized, Ease, Time uint32
	Priority                       int8
}

func (s *CurrentTree) AuditMultiTargets() (CurrentMultiTargetAudit, error) {
	return s.auditMultiTargets(nil)
}

func (s *CurrentTree) auditMultiTargets(cells map[*currentBlend]int) (CurrentMultiTargetAudit, error) {
	var out CurrentMultiTargetAudit
	inputs := newCurrentMultiInputAudit(&out)
	nodes := make(map[*plotCurrentAV]int, len(s.nodes))
	for id, n := range s.nodes {
		if n != nil {
			nodes[n] = id
		}
	}
	controllers := make(map[*currentTimeController]int)
	if cells == nil {
		cells = make(map[*currentBlend]int)
	}
	for id, node := range s.nodes {
		if node == nil {
			continue
		}
		seen := make(map[*currentTimeController]bool)
		for c := node.controller; c != nil; c = c.next {
			if seen[c] {
				return out, unsupportedCurrent("CURRENT Multi audit reached a cyclic controller chain")
			}
			seen[c] = true
			if c.multi == nil {
				continue
			}
			ordinal, found := controllers[c]
			if !found {
				ordinal = len(out.Controllers)
				controllers[c] = ordinal
				m := c.multi
				if len(m.blends) != int(m.count) || len(m.targets) != int(m.count) {
					return out, unsupportedCurrent("CURRENT Multi audit lost its physical array")
				}
				row := CurrentMultiTargetState{Record: c.record, Count: m.count, Flags: c.clock.Flags,
					Parameters: [4]uint32{math.Float32bits(c.clock.Frequency), math.Float32bits(c.clock.Phase), math.Float32bits(c.clock.Start), math.Float32bits(c.clock.Stop)}}
				if c.state == nil {
					return out, unsupportedCurrent("CURRENT Multi audit lost its Time body")
				}
				row.Clock = [4]uint32{math.Float32bits(c.state.first), math.Float32bits(c.state.last), math.Float32bits(c.state.accumulated), math.Float32bits(c.state.scaled)}
				row.ClockKey, row.ClockForced = c.state.key, c.state.forced
				for j, b := range m.blends {
					if b == nil || b.life == nil {
						return out, unsupportedCurrent("CURRENT Multi audit has no physical embedded header")
					}
					if b.life.terminal || b.life.retired || b.attachment != nil || b.removal != nil || b.deletingInputs {
						return out, unsupportedCurrent("CURRENT Multi audit has an incomplete physical Blend continuation")
					}
					target := -1
					if m.targets[j] != nil {
						var ok bool
						target, ok = nodes[m.targets[j]]
						if !ok {
							return out, unsupportedCurrent("CURRENT Multi audit target is foreign to its tree")
						}
					}
					row.Targets = append(row.Targets, target)
					bank, ok := cells[b]
					if !ok {
						bank = len(cells)
						cells[b] = bank
					}
					if b.cachedScalar != nil || b.cachedPoint3 != nil {
						return out, unsupportedCurrent("CURRENT Multi audit reached a non-Transform cached receiver")
					}
					cached, err := inputs.input(b.cached)
					if err != nil {
						return out, err
					}
					cell := CurrentMultiTargetCellState{Identity: bank, Flags: b.flags, Count: b.count, Single: b.single,
						Capacity: len(b.slots), High: b.high, Next: b.next, Last: math.Float32bits(b.last), Threshold: math.Float32bits(b.threshold),
						SingleTime: math.Float32bits(b.singleTime), HighSum: math.Float32bits(b.highSum), NextSum: math.Float32bits(b.nextSum), HighEase: math.Float32bits(b.highEase),
						CachedInput: cached}
					for _, slot := range b.slots {
						observed, err := inputs.slot(slot)
						if err != nil {
							return out, err
						}
						observed.Weight, observed.Normalized, observed.Ease, observed.Time = math.Float32bits(slot.weight), math.Float32bits(slot.normalized), math.Float32bits(slot.ease), math.Float32bits(slot.time)
						observed.Priority = slot.priority
						cell.Slots = append(cell.Slots, observed)
					}
					row.Cells = append(row.Cells, cell)
				}
				out.Controllers = append(out.Controllers, row)
			}
			out.Bindings = append(out.Bindings, CurrentMultiTargetBinding{id, ordinal})
		}
	}
	if err := inputs.finish(); err != nil {
		return out, err
	}
	return out, nil
}
