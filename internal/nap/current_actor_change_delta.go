// SPDX-License-Identifier: MIT
package nap

import (
	"maps"
	"math"
	"slices"
)

type currentSelectHeaderEdges struct {
	next         *currentTimeController
	target       *plotCurrentAV
	multiTargets []*plotCurrentAV
}
type currentActorSelectDelta struct {
	actor                              *CurrentActor
	tool                               *currentKFMTool
	baseSequences                      []*currentActorSequence
	baseOwners                         []*CurrentControllerSequenceSlot
	baseLoaded                         map[uint16]*currentActorSequence
	baseControllers                    map[int]*currentManagedController
	basePaletteBuckets                 []*currentPhysicalAVPaletteEntry
	added                              []*currentActorSequence
	sequences                          []*currentActorSequence
	owners                             []*CurrentControllerSequenceSlot
	ownerStores                        map[*CurrentControllerSequenceSlot]currentSourceRootSlot
	names                              map[string]int
	controllers                        map[int]*currentManagedController
	producers                          map[*currentManagedController][]currentManagedTarget
	chains                             map[int][]int32
	removed                            map[int]bool
	heads                              map[*plotCurrentAV]*currentTimeController
	headers                            map[*currentTimeController]currentSelectHeaderEdges
	palette                            *currentPhysicalAVPalette
	paletteBuckets                     []*currentPhysicalAVPaletteEntry
	paletteCount                       uint32
	transforms                         currentKFTransforms
	bools                              currentKFBools
	data                               currentTransformDataBank
	xyz                                currentXYZBank
	pathChanged                        bool
	oldPath, path                      currentKFMString
	registrationBase, nextRegistration uint64
	stores                             *currentActorSelectStores
}

type currentSelectHeaderBefore struct {
	value   currentTimeController
	targets []*plotCurrentAV
	blends  []*currentBlend
}
type currentSelectSequenceBefore struct {
	value       currentActorSequence
	bindings    []currentSequenceBinding
	attachments []currentSequenceAttachment
}
type currentActorSelectBefore struct {
	actor              *CurrentActor
	line               *currentCloneLineage
	value              CurrentActor
	nodes              []*plotCurrentAV
	actors             []*CurrentActor
	imports            []*CurrentImport
	sequences          []*currentActorSequence
	owners             []*CurrentControllerSequenceSlot
	loaded             map[uint16]*currentActorSequence
	sequenceState      map[*currentActorSequence]currentSelectSequenceBefore
	headers            map[*currentTimeController]currentSelectHeaderBefore
	heads              map[*plotCurrentAV]*currentTimeController
	controllers        map[int]*currentManagedController
	created            map[int]currentCreatedController
	candidates         map[currentKFControllerIdentity]int
	nextID             int
	palette            *currentPhysicalAVPalette
	paletteScene       *plotCurrentAV
	paletteEntries     map[*currentPhysicalAVPaletteEntry]currentPhysicalAVPaletteEntry
	paletteSize        int
	paletteBuckets     []*currentPhysicalAVPaletteEntry
	bank               *currentControllerBank
	path               currentKFMString
	registrations      []*currentEventRegistration
	registrationValues map[*currentEventRegistration]currentEventRegistration
	transforms         currentKFTransforms
	bools              currentKFBools
	data               currentTransformDataBank
	xyz                currentXYZBank
}

func newCurrentActorSelectBefore(a *CurrentActor, line *currentCloneLineage) (*currentActorSelectBefore, error) {
	g := line.animation.actorGraphs[a]
	if g == nil || g.source != a || g.actor == nil || g.banks[a.currentControllerBank] == nil ||
		line.animation.managers[a.currentActorManager] == nil || !line.animation.managerGraphs[a.currentActorManager] ||
		a.physicalKFM.value == nil || a.physicalKFM.value.resourceQuery != nil {
		return nil, unsupportedCurrent("Plot Select lacks its completed Actor, bank, manager or KFM correspondence")
	}
	b := &currentActorSelectBefore{actor: a, line: line, value: *a,
		nodes: slices.Clone(line.source.nodes), actors: slices.Clone(line.source.actors), imports: slices.Clone(line.source.imports),
		sequences: slices.Clone(a.sequences), owners: slices.Clone(a.sequenceOwners),
		loaded: make(map[uint16]*currentActorSequence), sequenceState: make(map[*currentActorSequence]currentSelectSequenceBefore),
		headers: make(map[*currentTimeController]currentSelectHeaderBefore), heads: make(map[*plotCurrentAV]*currentTimeController),
		controllers: maps.Clone(a.controllers), created: maps.Clone(a.created), candidates: maps.Clone(a.candidates), nextID: a.nextID,
		palette: a.palette, paletteScene: a.palette.scene, paletteSize: len(a.palette.buckets), bank: a.currentControllerBank, paletteBuckets: slices.Clone(a.palette.buckets),
		paletteEntries: make(map[*currentPhysicalAVPaletteEntry]currentPhysicalAVPaletteEntry),
		path:           a.physicalKFM.value.resourcePath, registrations: slices.Clone(a.registrations),
		registrationValues: make(map[*currentEventRegistration]currentEventRegistration),
		transforms:         maps.Clone(a.transforms), bools: maps.Clone(a.bools), data: maps.Clone(a.transformData), xyz: maps.Clone(a.transformXYZ)}
	for _, first := range a.loaded.buckets {
		for n := first; n != nil; n = n.next {
			if g.sequences[n.sequence] == nil || line.animation.sequences[n.sequence.physical] == nil {
				return nil, unsupportedCurrent("Plot Select loaded allocation was not part of its completed Clone")
			}
			b.loaded[n.id] = n.sequence
			b.sequenceState[n.sequence] = currentSelectSequenceBefore{value: *n.sequence,
				bindings: slices.Clone(n.sequence.bindings), attachments: slices.Clone(n.sequence.attachments)}
		}
	}
	for _, seq := range a.sequences {
		if seq != nil {
			b.sequenceState[seq] = currentSelectSequenceBefore{value: *seq, bindings: slices.Clone(seq.bindings), attachments: slices.Clone(seq.attachments)}
		}
	}
	for c := range line.animation.controllers {
		old := currentSelectHeaderBefore{value: *c}
		if c.multi != nil {
			old.targets = slices.Clone(c.multi.targets)
			old.blends = slices.Clone(c.multi.blends)
		}
		b.headers[c] = old
	}
	for _, node := range b.nodes {
		b.heads[node] = node.controller
	}
	for _, first := range a.palette.buckets {
		for e := first; e != nil; e = e.next {
			b.paletteEntries[e] = *e
		}
	}
	for _, r := range b.registrations {
		if r != nil {
			b.registrationValues[r] = *r
		}
	}
	return b, nil
}

func cloneCurrentSelectChains(source map[int][]int32) map[int][]int32 {
	out := make(map[int][]int32, len(source))
	for k, v := range source {
		out[k] = slices.Clone(v)
	}
	return out
}

func (b *currentActorSelectBefore) finish(stores *currentActorSelectStores) (*currentActorSelectDelta, error) {
	a, old, m := b.actor, &b.value, b.line.animation
	if a.currentActorManager != old.currentActorManager || a.currentControllerBank != b.bank ||
		a.physicalKFM.value != old.physicalKFM.value || a.physicalBody.node != old.physicalBody.node ||
		!slices.Equal(b.nodes, b.line.source.nodes) || !slices.Equal(b.actors, b.line.source.actors) ||
		!slices.Equal(b.imports, b.line.source.imports) || a.current != old.current || a.pending != old.pending ||
		a.actorPhase != old.actorPhase || math.Float32bits(a.actorNow) != math.Float32bits(old.actorNow) ||
		a.effects.SequenceAttachCalls != old.effects.SequenceAttachCalls || a.effects.SequenceDetachCalls != old.effects.SequenceDetachCalls ||
		a.effects.SequencePublications != old.effects.SequencePublications || a.effects.Callbacks != old.effects.Callbacks ||
		a.effects.CallbackRebuilds != old.effects.CallbackRebuilds || len(a.events) != len(old.events) {
		return nil, unsupportedCurrent("retained Select changed an execution owner, TIME or callback prefix")
	}
	if a.nextID != b.nextID || !maps.Equal(a.created, b.created) || !maps.Equal(a.candidates, b.candidates) {
		return nil, unsupportedCurrent("retained Select requires a new controller allocation/namespace")
	}
	d := &currentActorSelectDelta{actor: a, tool: a.physicalKFM.value, baseSequences: b.sequences, baseOwners: b.owners, baseLoaded: b.loaded, baseControllers: b.controllers, basePaletteBuckets: b.paletteBuckets, sequences: slices.Clone(a.sequences), owners: slices.Clone(a.sequenceOwners),
		ownerStores: make(map[*CurrentControllerSequenceSlot]currentSourceRootSlot), names: maps.Clone(a.sequenceNames),
		controllers: maps.Clone(a.controllers), producers: make(map[*currentManagedController][]currentManagedTarget),
		chains: cloneCurrentSelectChains(a.chains), removed: maps.Clone(a.removed),
		heads: make(map[*plotCurrentAV]*currentTimeController), headers: make(map[*currentTimeController]currentSelectHeaderEdges),
		palette: a.palette, paletteBuckets: slices.Clone(a.palette.buckets), paletteCount: a.palette.count,
		transforms: make(currentKFTransforms), bools: make(currentKFBools), data: make(currentTransformDataBank), xyz: make(currentXYZBank),
		oldPath: b.path, path: a.physicalKFM.value.resourcePath, registrationBase: old.nextRegistration,
		nextRegistration: a.nextRegistration, stores: stores}
	if len(a.sequences) < len(b.sequences) || len(a.sequenceOwners) < len(b.owners) {
		return nil, unsupportedCurrent("retained Select removed a manager slot")
	}
	for j, s := range b.sequences {
		if s != nil && (a.sequences[j] != s || a.sequenceOwners[j] != b.owners[j]) {
			return nil, unsupportedCurrent("retained Select replaced an existing manager allocation")
		}
	}
	for id, s := range b.loaded {
		if a.loaded.get(id) != s {
			return nil, unsupportedCurrent("retained Select evicted or replaced a loaded allocation")
		}
		saved := b.sequenceState[s]
		v := &saved.value
		if s.manager != v.manager || s.physical != v.physical || s.clip != v.clip || s.link != v.link ||
			s.time != v.time || math.Float32bits(s.input) != math.Float32bits(v.input) || s.active != v.active ||
			s.detaching != v.detaching || s.detachIndex != v.detachIndex || !slices.Equal(s.bindings, saved.bindings) ||
			!slices.Equal(s.attachments, saved.attachments) {
			return nil, unsupportedCurrent("retained Select changed an old Sequence execution")
		}
	}
	for _, head := range a.loaded.buckets {
		var added []*currentActorSequence
		for n := head; n != nil; n = n.next {
			if _, old := b.loaded[n.id]; !old {
				added = append(added, n.sequence)
			}
		}
		slices.Reverse(added)
		d.added = append(d.added, added...)
	}
	for j, s := range a.sequences {
		if s == nil {
			continue
		}
		if b.sequenceState[s].value.physical != nil {
			continue
		}
		if s.active || len(s.attachments) != 0 || s.detaching || s.physical == nil || s.physical.legacy != nil ||
			j >= len(a.sequenceOwners) || a.sequenceOwners[j] == nil {
			return nil, unsupportedCurrent("retained Select new Sequence is outside completed physical Transform/Bool scope")
		}
		d.ownerStores[a.sequenceOwners[j]] = a.sequenceOwners[j].slot
	}
	for id, p := range b.controllers {
		if a.controllers[id] != p {
			return nil, unsupportedCurrent("retained Select replaced a producer")
		}
	}
	for _, p := range a.controllers {
		if p == nil || p.bank != a.currentControllerBank || p.physical != nil && m.controllers[p.physical] == nil {
			return nil, unsupportedCurrent("retained Select producer lacks its existing bank/header")
		}
		for _, t := range p.targets {
			if t.blend != nil && m.blends[t.blend] == nil {
				return nil, unsupportedCurrent("retained Select requires a new Blend allocation")
			}
		}
		d.producers[p] = slices.Clone(p.targets)
	}
	for c, saved := range b.headers {
		v := &saved.value
		if c.life.terminal != v.life.terminal || c.life.retired != v.life.retired ||
			c.input != v.input || c.scalar != v.scalar || c.point3 != v.point3 || c.singleBlend != v.singleBlend ||
			c.visibility != v.visibility || c.visibilityBlend != v.visibilityBlend || c.multi != v.multi ||
			c.propertyTarget != v.propertyTarget || c.loaded != v.loaded || c.linked != v.linked ||
			c.clock.Flags&^uint16(0x20) != v.clock.Flags&^uint16(0x20) {
			return nil, unsupportedCurrent("retained Select retired or replaced an existing controller/input")
		}
		edges := currentSelectHeaderEdges{next: c.next, target: c.target}
		changed := c.next != v.next || c.target != v.target
		if c.multi != nil {
			if !slices.Equal(c.multi.blends, saved.blends) || len(c.multi.targets) != len(saved.targets) ||
				c.multi.blendsFreed || c.multi.targetsFreed || c.multi.deleting {
				return nil, unsupportedCurrent("retained Select changed existing Multi allocations")
			}
			if !slices.Equal(c.multi.targets, saved.targets) {
				edges.multiTargets = slices.Clone(c.multi.targets)
				changed = true
			}
		}
		if changed {
			if c.next != nil && m.controllers[c.next] == nil || c.target != nil && m.avs[c.target] == nil {
				return nil, unsupportedCurrent("retained Select reached an unknown controller/AV")
			}
			for _, av := range edges.multiTargets {
				if av != nil && m.avs[av] == nil {
					return nil, unsupportedCurrent("retained Multi target is outside the copied graph")
				}
			}
			d.headers[c] = edges
		}
	}
	for av, head := range b.heads {
		if av.controller != head {
			if av.controller != nil && m.controllers[av.controller] == nil {
				return nil, unsupportedCurrent("retained Select created a new AV controller head")
			}
			d.heads[av] = av.controller
		}
	}
	for c := range stores.controllers {
		if m.controllers[c] == nil || c.life.kind != "NiTransformController" && c.life.kind != "NiVisController" && c.life.kind != "NiMultiTargetTransformController" {
			return nil, unsupportedCurrent("retained Select reached an unqualified controller receiver")
		}
	}
	for blend := range stores.blends {
		if m.blends[blend] == nil || blend.life == nil || blend.life.terminal {
			return nil, unsupportedCurrent("retained Select reached a new or retired Blend")
		}
	}
	if a.palette != b.palette || a.palette.scene != b.paletteScene || len(a.palette.buckets) != b.paletteSize {
		return nil, unsupportedCurrent("retained Select replaced its Palette")
	}
	for e, old := range b.paletteEntries {
		if *e != old {
			return nil, unsupportedCurrent("retained Select replaced an existing Palette entry")
		}
	}
	for key, state := range a.transforms {
		if b.transforms[key] != state {
			if key.physical == nil || state != key.physical.sampled {
				return nil, unsupportedCurrent("retained Select Transform bank lost its actual sampler")
			}
			d.transforms[key] = state
		}
	}
	for key, state := range a.bools {
		if b.bools[key] != state {
			if key.scalar == nil || state != key.scalar.boolean {
				return nil, unsupportedCurrent("retained Select Bool bank lost its actual sampler")
			}
			d.bools[key] = state
		}
	}
	for key, v := range a.transformData {
		if b.data[key] != v {
			if v == nil {
				return nil, unsupportedCurrent("retained Select Data has a NULL observation")
			}
			d.data[key] = v
		}
	}
	for key, v := range a.transformXYZ {
		if b.xyz[key] != v {
			d.xyz[key] = v
		}
	}
	for k := range b.transforms {
		if a.transforms[k] == nil {
			return nil, unsupportedCurrent("retained Select removed an old Transform observation")
		}
	}
	for k := range b.bools {
		if a.bools[k] == nil {
			return nil, unsupportedCurrent("retained Select removed an old Bool observation")
		}
	}
	if a.physicalKFM.value.resourceQuery != nil {
		return nil, unsupportedCurrent("retained Select left an unfinished KFM query")
	}
	d.pathChanged = d.oldPath != d.path
	if d.pathChanged && d.oldPath.buffer != nil && !d.oldPath.buffer.released {
		return nil, unsupportedCurrent("retained Select replaced a resource path before its old raw release")
	}
	if len(a.registrations) < len(b.registrations) {
		return nil, unsupportedCurrent("retained Select removed registrations")
	}
	for j, r := range b.registrations {
		if r != nil && (a.registrations[j] != r || *r != b.registrationValues[r]) {
			return nil, unsupportedCurrent("retained Select changed an existing registration")
		}
	}
	if uint64(len(stores.registrations)) != a.nextRegistration-old.nextRegistration {
		return nil, unsupportedCurrent("retained Select registration witness is incomplete")
	}
	for _, r := range stores.registrations {
		if r == nil || int(r.slot) >= len(a.registrations) || a.registrations[r.slot] != r ||
			int(r.slot) < len(b.registrations) && b.registrations[r.slot] != nil {
			return nil, unsupportedCurrent("retained Select registration replaced an old slot")
		}
	}
	return d, nil
}
