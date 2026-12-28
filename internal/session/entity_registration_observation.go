//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type UnitEntityRegistration struct {
	Serial, Generation, TimeOrdinal                           uint64
	Incarnation                                               uint32
	Flags                                                     uint32
	ClockWords                                                [5]uint32
	DescriptorPresent, EntryPresent, DescriptorMatchesEntry   bool
	DescriptorWords                                           [4]uint32
	TimeRegistrations                                         int
	SpatialCount                                              uint32
	SpatialMember, SpatialOwnerCurrent, PreviousSpatialMember bool

	host       *services
	sdk        uintptr
	holder     unsafe.Pointer
	binding    *entityBinding
	body       *UnitBody
	runtime    *unitBodyRuntime
	tree       *nap.CurrentTree
	rootIndex  int
	root       nap.CurrentAVReference
	descriptor *presentation.UnitSpatialDescriptor
	entry      *presentation.EntitySpatialEntry
	owner      *presentation.EntitySpatialOwner
}

func (o UnitEntityRegistration) SameBody(other UnitEntityRegistration) bool {
	return o.host != nil && o.host == other.host && o.sdk == other.sdk &&
		o.holder == other.holder && o.binding == other.binding &&
		o.body == other.body && o.runtime == other.runtime &&
		o.tree == other.tree && o.rootIndex == other.rootIndex &&
		o.root == other.root && o.Serial == other.Serial &&
		o.Generation == other.Generation && o.Incarnation == other.Incarnation
}
func (o UnitEntityRegistration) SameDescriptor(other UnitEntityRegistration) bool {
	return o.descriptor != nil && o.descriptor == other.descriptor
}
func (o UnitEntityRegistration) SameSpatialEntry(other UnitEntityRegistration) bool {
	return o.entry != nil && o.entry == other.entry
}

func ObserveUnitEntityRegistration(p gamecore.Provider, ref UnitRef, previous *UnitEntityRegistration) (UnitEntityRegistration, error) {
	var out UnitEntityRegistration
	h, err := postMenuOwner(p)
	if err != nil {
		return out, err
	}
	var binding *entityBinding
	var holder unsafe.Pointer
	for key, candidate := range h.entities.byHolder {
		if candidate == nil || candidate.Kind != UnitEntity || candidate.UnitBody == nil || candidate.UnitBody.Unit != ref {
			continue
		}
		if binding != nil {
			return out, errors.New("Unit registration observation found ambiguous physical BODY")
		}
		binding, holder = candidate, key
	}
	if binding == nil || binding.UnitBody.runtime == nil {
		return out, errors.New("Unit registration observation requires its actual restored BODY")
	}
	body := binding.UnitBody
	runtime := body.runtime
	q := unitSubQueries{provider: p, host: h, binding: binding, body: body, parent: true}
	if err := q.check(); err != nil {
		return out, err
	}
	if h.entities.bySDK[binding.sdk] != holder || runtime.host != h ||
		runtime.binding != binding || runtime.parent != &binding.unitFields ||
		runtime.tree == nil || runtime.parentRoot < 0 || runtime.parentOwner.Borrow().IsNull() {
		return out, errors.New("Unit registration observation lost its physical Parent ownership")
	}
	if _, err := runtime.tree.Parent(runtime.parentRoot); err != nil {
		return out, err
	}
	if runtime.failed != nil {
		return out, runtime.failed
	}
	owner, err := h.currentEntitySpatial()
	if err != nil {
		return out, err
	}
	fields := &binding.unitFields
	out = UnitEntityRegistration{
		Serial: binding.Serial, Generation: body.Generation, Incarnation: runtime.incarnation,
		Flags: fields.Flags, TimeOrdinal: binding.unitTimeOrdinal,
		ClockWords: [5]uint32{math.Float32bits(fields.Time), math.Float32bits(fields.Remaining),
			math.Float32bits(fields.PoseTime), math.Float32bits(fields.PoseDelta), math.Float32bits(fields.Rate)},
		DescriptorPresent: fields.Descriptor != nil, EntryPresent: binding.unitSpatial != nil,
		SpatialCount: owner.Count(), SpatialMember: owner.Contains(binding.unitSpatial),
		SpatialOwnerCurrent: binding.unitSpatialOwner == owner && binding.unitSpatialHost == h,
		host:                h, sdk: binding.sdk, holder: holder, binding: binding, body: body, runtime: runtime,
		tree: runtime.tree, rootIndex: runtime.parentRoot, root: runtime.parentOwner.Borrow(),
		descriptor: fields.Descriptor, entry: binding.unitSpatial, owner: binding.unitSpatialOwner,
	}
	if d := fields.Descriptor; d != nil {
		out.DescriptorWords = [4]uint32{math.Float32bits(d.Center[0]), math.Float32bits(d.Center[1]), math.Float32bits(d.Center[2]), math.Float32bits(d.Radius)}
	}
	if out.entry != nil {
		out.DescriptorMatchesEntry = out.entry.Model() == binding && out.entry.Descriptor() == fields.Descriptor
	}
	list := &h.entities.time
	if list.root.next != nil {
		seen := 0
		for n := list.root.next; n != &list.root; n = n.next {
			seen++
			if n == nil || n.owner != list || seen > list.count {
				return out, errors.New("Unit registration observation found a broken TIME list")
			}
			if n.model == binding {
				out.TimeRegistrations++
			}
		}
		if seen != list.count {
			return out, errors.New("Unit registration observation found a mismatched TIME count")
		}
	}
	if previous != nil {
		if !out.SameBody(*previous) {
			return out, errors.New("previous Unit registration token belongs to another BODY lifetime")
		}
		out.PreviousSpatialMember = previous.owner.Contains(previous.entry)
	}
	return out, nil
}
