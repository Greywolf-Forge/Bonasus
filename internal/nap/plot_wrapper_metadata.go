// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
	"strings"
)

type plotWrapperAction struct {
	child, object, extra int
	token                string
}

func plotCurrentActionSlots(records []NIFRecordRange, object int) ([]int, string, error) {
	var slots []int
	hasAction := false
	for _, ref := range records[object].References {
		if ref.Value < 0 || !strings.HasPrefix(ref.Role, "extra[") {
			continue
		}
		i := int(ref.Value)
		if i >= len(records) {
			return nil, "", errors.New("Plot fallback extra outside record table")
		}
		slots = append(slots, i)
		if r := records[i]; r.Type == "NiStringExtraData" && !hasAction {
			hasAction = len(plotActionWords(nil, r.ExtraString)) != 0
		}
	}
	if !hasAction {
		return nil, "", nil
	}
	for _, i := range slots {
		if n := records[i].Name; n == "" || strings.ContainsRune(n, '\x00') {
			return nil, "Plot fallback metadata requires CURRENT extra names", nil
		}
	}
	slices.SortStableFunc(slots, func(a, b int) int { return strings.Compare(records[a].Name, records[b].Name) })
	return slices.CompactFunc(slots, func(a, b int) bool { return records[a].Name == records[b].Name }), "", nil
}

func (m *PlotModel) visitFallbackActions(visit func(plotWrapperAction) bool) (string, error) {
	type frame struct{ object, next int }
	for child, rig := range []*Rig{m.Body, m.Freeze} {
		if rig == nil {
			continue
		}
		walk := &rig.geometry.Walk
		if len(walk.Roots) != 1 {
			return "Plot fallback requires one source root", nil
		}
		root := int(walk.Roots[0].Value)
		records := walk.Records
		if root < 0 || root >= len(records) || records[root].Local == nil {
			return "", errors.New("invalid Plot fallback root")
		}
		stack := []frame{{object: root}}
		seen := map[int]bool{root: true}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			r := &records[top.object]
			if top.next < len(r.References) {
				ref := r.References[top.next]
				top.next++
				if ref.Value < 0 || !strings.HasPrefix(ref.Role, "child[") {
					continue
				}
				id := int(ref.Value)
				if id >= len(records) || records[id].Local == nil {
					return "", errors.New("invalid Plot fallback child")
				}
				if seen[id] {
					return "Plot fallback metadata requires distinct AV occurrences", nil
				}
				seen[id] = true
				stack = append(stack, frame{object: id})
				continue
			}
			id := top.object
			stack = stack[:len(stack)-1]
			slots, reason, err := plotCurrentActionSlots(records, id)
			if err != nil || reason != "" {
				return reason, err
			}
			for _, extra := range slots {
				entry := records[extra]
				if entry.Type != "NiStringExtraData" {
					continue
				}
				for _, token := range plotActionWords(nil, entry.ExtraString) {
					if !visit(plotWrapperAction{child, id, extra, token}) {
						return "", nil
					}
				}
			}
		}
	}
	return "", nil
}
