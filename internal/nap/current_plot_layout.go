// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strings"
	"weak"
)

type plotRecordCache map[int]weak.Pointer[plotRecordLayout]

type plotRecordLayout struct {
	records    []NIFRecordRange
	graph      []sceneObject
	order      []int
	billboards bool
	slots      []int
}

func (tree *CurrentTree) projectPlotRecord(id, index int, objects map[int]int) NIFRecordRange {
	n := tree.nodes[id]
	record := *n.record
	record.Index = uint32(index)
	local := rawPlotTransform(n.local)
	record.Local, record.Flags = &local, n.flags
	record.References = nil
	for _, ref := range n.record.References {
		if !strings.HasPrefix(ref.Role, "child[") {
			record.References = append(record.References, ref)
		}
	}
	for slot, child := range n.children {
		value := int32(-1)
		if child >= 0 {
			value = int32(objects[child])
		}
		record.References = append(record.References, NIFRawReference{Role: fmt.Sprintf("child[%d]", slot), Value: value})
	}
	return record
}

func (v *plotRecordLayout) matches(tree *CurrentTree, order []int, objects map[int]int) bool {
	if v == nil || len(v.slots) != len(order) {
		return false
	}
	for j, id := range order {
		node := tree.nodes[id]
		idx := objects[id]
		if idx != v.order[j] || v.slots[j] != len(node.children) {
			return false
		}
		r := &v.records[idx]
		local := rawPlotTransform(node.local)

		if r.Name != node.record.Name || r.Flags != node.flags || !sameRawTransform(r.Local, &local) {
			return false
		}

		refs := r.References[len(r.References)-len(node.children):]
		for slot, child := range node.children {
			value := int32(-1)
			if child >= 0 {
				value = int32(objects[child])
			}
			if refs[slot].Value != value {
				return false
			}
		}
	}
	return true
}

func (c *CurrentAsset) rememberPlotLayout(root int, tree *CurrentTree, order []int, rig *Rig) {
	v := &plotRecordLayout{
		records: rig.geometry.Walk.Records, graph: rig.graph, order: rig.order, billboards: rig.billboards,
		slots: make([]int, len(order)),
	}
	for j, id := range order {
		v.slots[j] = len(tree.nodes[id].children)
	}
	if c.plotLayouts == nil {
		c.plotLayouts = make(plotRecordCache)
	}
	rig.plotLayout = v
	c.plotLayouts[root] = weak.Make(v)
}
