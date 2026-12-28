// SPDX-License-Identifier: MIT
package nap

import (
	"maps"
	"slices"
)

func (d *currentActorSelectDelta) requireCopyScope(line *currentCloneLineage) error {
	m := line.animation
	g := m.actorGraphs[d.actor]
	if g == nil || g.actor == nil || g.banks[d.actor.currentControllerBank] == nil ||
		m.managers[d.actor.currentActorManager] == nil || !m.managerGraphs[d.actor.currentActorManager] {
		return unsupportedCurrent("Select delta lacks the existing actor/bank/manager Clone endpoints")
	}

	sourceTool, tool := d.actor.physicalKFM.value, g.actor.physicalKFM.value
	if sourceTool == nil || d.tool != sourceTool || tool == nil || m.kfmTools[sourceTool] != tool ||
		!tool.life.snapshot || tool.life.terminal || !tool.loaded || tool.resourceQuery != nil ||
		g.actor.physicalKFM.pendingRetain {
		return unsupportedCurrent("Select delta lacks its exact completed KFM Tool receiver")
	}
	if d.pathChanged && tool.resourcePath.present &&
		(tool.resourcePath.released || tool.resourcePath.buffer != nil && tool.resourcePath.buffer.released) {
		return unsupportedCurrent("Select delta reached an already released KFM resource buffer")
	}
	var input func(currentSourceRootReference) error
	input = func(ref currentSourceRootReference) error {
		if ref.isNull() {
			return nil
		}
		if p := ref.interpolator; p != nil && ref == (currentSourceRootReference{interpolator: p}) {
			if p.life.terminal || !p.loaded || p.sampled == nil || p.lookAt != nil || p.compact != nil ||
				p.compactData != nil || p.compactBasis != nil {
				return unsupportedCurrent("Select delta requires an ordinary completed physical Transform input")
			}
			if data := p.data; data != nil {
				if data.life.terminal || !data.loaded || data.pending != nil {
					return unsupportedCurrent("Select delta has incomplete Transform Data")
				}
				if m.data[data] == nil && data.xyz != nil && m.xyz[data.xyz] != nil {
					return unsupportedCurrent("Select delta new Data would reparent an existing XYZ key")
				}
			}
			return nil
		}
		if p := ref.scalar; p != nil && ref == (currentSourceRootReference{scalar: p}) {
			if p.life.terminal || !p.loaded || p.boolean == nil || p.floating != nil || p.compact != nil ||
				p.compactData != nil || p.compactBasis != nil || p.data.pendingRetain {
				return unsupportedCurrent("Select delta requires a completed physical Bool input")
			}
			return nil
		}
		return unsupportedCurrent("Select delta input is outside physical Transform/Bool scope")
	}
	track := func(t *trackBinding) error {
		if t == nil || m.tracks[t] != nil {
			return nil
		}
		if t.sourceInput.current != nil || t.sourceInput.point3 != nil {
			return unsupportedCurrent("Select delta track references an unqualified live playback")
		}
		return input(t.physicalInput.root())
	}
	clips := make(map[*Clip]bool)
	stableTracks := make(map[*trackBinding]*Clip)
	for _, s := range d.sequences {
		if s == nil || g.sequences[s] != nil {
			continue
		}
		p := s.physical
		if p == nil || s != &p.currentActorSequence || p.physical != p || p.life.terminal ||
			p.legacy != nil || s.manager != d.actor.currentActorManager || s.clip == nil || s.active ||
			len(s.attachments) != 0 || s.detaching || p.reference != nil && m.sequences[p.reference] == nil ||
			s.link != nil && g.sequences[s.link] == nil {
			return unsupportedCurrent("Select delta new Sequence is outside its completed retained graph")
		}
		if s.physicalSource == nil || s.physicalSource.pending != nil {
			return unsupportedCurrent("Select delta Sequence lacks its completed KF acquisition")
		}
		if p.sourceManager != (currentSourceRootReference{}) &&
			p.sourceManager != (currentSourceRootReference{controller: d.actor.currentActorManager.physical}) {
			return unsupportedCurrent("Select delta Sequence refers to a foreign manager")
		}
		for _, block := range p.blocks {
			if err := input(block.input.value.root()); err != nil {
				return err
			}
			c := block.controller.value.controller
			if !block.controller.value.isNull() && (block.controller.value.root() != (currentSourceRootReference{controller: c}) || m.controllers[c] == nil) ||
				block.blend != nil && m.blends[block.blend] == nil {
				return unsupportedCurrent("Select delta controlled block requires a new header/Blend")
			}
		}
		if frame := p.binding; frame != nil && (!frame.done || frame.pendingSingleBlend != nil ||
			frame.sortBlock.blend != nil && m.blends[frame.sortBlock.blend] == nil) {
			return unsupportedCurrent("Select delta retains an unfinished or new binding owner")
		}
		if !clips[s.clip] && m.clips[s.clip] == nil {
			clips[s.clip] = true
			for j := range s.clip.bindings {
				t := &s.clip.bindings[j]
				if m.tracks[t] != nil || stableTracks[t] != nil && stableTracks[t] != s.clip {
					return unsupportedCurrent("Select delta Clip would remap an existing stable track address")
				}
				stableTracks[t] = s.clip
				if err := track(t); err != nil {
					return err
				}
			}
		}
		for _, binding := range s.bindings {
			if binding.producer != nil && binding.producer.bank != d.actor.currentControllerBank {
				return unsupportedCurrent("Select delta binding would create a foreign bank")
			}
			if err := track(binding.track); err != nil {
				return err
			}
			if err := track(binding.source); err != nil {
				return err
			}
		}
	}
	for producer, targets := range d.producers {
		if producer == nil || producer.bank != d.actor.currentControllerBank || g.banks[producer.bank] == nil {
			return unsupportedCurrent("Select delta producer would create a new bank")
		}
		if producer.physical != nil && m.controllers[producer.physical] == nil {
			return unsupportedCurrent("Select delta producer would create a new controller")
		}
		for _, t := range targets {
			if t.blend != nil && m.blends[t.blend] == nil {
				return unsupportedCurrent("Select delta producer would create a new Blend")
			}
			if err := track(t.track); err != nil {
				return err
			}
		}
	}
	for key, state := range d.transforms {
		if key.current != nil || key.physical == nil || state != key.physical.sampled {
			return unsupportedCurrent("Select delta Transform alias is not its physical sampler")
		}
		if err := input(currentSourceRootReference{interpolator: key.physical}); err != nil {
			return err
		}
	}
	for key, state := range d.bools {
		if key.current != nil || key.scalar == nil || state != key.scalar.boolean {
			return unsupportedCurrent("Select delta Bool alias is not its physical sampler")
		}
		if err := input(currentSourceRootReference{scalar: key.scalar}); err != nil {
			return err
		}
	}
	for _, view := range d.data {
		if view == nil {
			return unsupportedCurrent("Select delta has a NULL prepared Data view")
		}

		if p := view.physical; p != nil && (view != p.prepared ||
			m.data[p] == nil && p.xyz != nil && m.xyz[p.xyz] != nil) {
			return unsupportedCurrent("Select delta prepared Data cannot reparent an old XYZ key")
		}
	}
	return nil
}

func (d *currentActorSelectDelta) rebase(base *currentCloneLineage) (*currentActorSelectDelta, *currentCloneLineage, error) {
	if d == nil || base == nil || base.animation == nil || d.stores == nil {
		return nil, nil, unsupportedCurrent("Select delta lacks its completed correspondence")
	}
	if err := d.requireCopyScope(base); err != nil {
		return nil, nil, err
	}
	line, err := base.fork()
	if err != nil {
		return nil, nil, err
	}
	m := line.animation
	g := m.actorGraphs[d.actor]

	for _, s := range d.sequences {
		if s != nil && g.sequences[s] == nil {
			m.clip(s.clip)
		}
	}
	out := &currentActorSelectDelta{actor: g.actor, tool: g.actor.physicalKFM.value, names: maps.Clone(d.names), removed: maps.Clone(d.removed),
		chains: cloneCurrentSelectChains(d.chains), registrationBase: d.registrationBase, nextRegistration: d.nextRegistration,
		stores: newCurrentActorSelectStores(), pathChanged: d.pathChanged,
		ownerStores: make(map[*CurrentControllerSequenceSlot]currentSourceRootSlot),
		controllers: make(map[int]*currentManagedController), producers: make(map[*currentManagedController][]currentManagedTarget),
		heads: make(map[*plotCurrentAV]*currentTimeController), headers: make(map[*currentTimeController]currentSelectHeaderEdges),
		transforms: make(currentKFTransforms), bools: make(currentKFBools), data: make(currentTransformDataBank), xyz: make(currentXYZBank),
		baseLoaded: make(map[uint16]*currentActorSequence), baseControllers: make(map[int]*currentManagedController)}
	for _, s := range d.sequences {
		out.sequences = append(out.sequences, g.sequenceCopy(s))
	}
	for _, s := range d.added {
		out.added = append(out.added, g.sequenceCopy(s))
	}
	for _, s := range d.baseSequences {
		out.baseSequences = append(out.baseSequences, g.sequenceCopy(s))
	}
	for _, slot := range d.owners {
		out.owners = append(out.owners, m.sequenceSlot(slot))
	}
	for _, slot := range d.baseOwners {
		out.baseOwners = append(out.baseOwners, m.sequenceSlot(slot))
	}
	for id, s := range d.baseLoaded {
		out.baseLoaded[id] = g.sequenceCopy(s)
	}
	for slot, value := range d.ownerStores {
		out.ownerStores[m.sequenceSlot(slot)] = m.sourceSlot(value)
	}
	for id, p := range d.controllers {
		out.controllers[id] = g.producerCopy(p)
	}
	for id, p := range d.baseControllers {
		out.baseControllers[id] = g.producerCopy(p)
	}
	for p, targets := range d.producers {
		cells := slices.Clone(targets)
		for j, t := range targets {
			cells[j].track = m.track(t.track)
			cells[j].blend = m.blend(t.blend)
		}
		out.producers[g.producerCopy(p)] = cells
	}
	for av, head := range d.heads {
		out.heads[m.av(av)] = m.controller(head)
	}
	for c, edges := range d.headers {
		v := currentSelectHeaderEdges{next: m.controller(edges.next), target: m.av(edges.target)}
		if edges.multiTargets != nil {
			v.multiTargets = make([]*plotCurrentAV, len(edges.multiTargets))
			for j, av := range edges.multiTargets {
				v.multiTargets[j] = m.av(av)
			}
		}
		out.headers[m.controller(c)] = v
	}
	out.palette = m.avPalettes[d.palette]
	if out.palette == nil {
		return nil, nil, unsupportedCurrent("Select delta lost its existing Palette")
	}
	out.paletteCount = d.paletteCount
	for _, e := range d.paletteBuckets {
		out.paletteBuckets = append(out.paletteBuckets, m.paletteEntry(e))
	}
	for _, e := range d.basePaletteBuckets {
		out.basePaletteBuckets = append(out.basePaletteBuckets, m.paletteEntry(e))
	}
	for key := range d.transforms {
		v := m.inputIdentity(key)
		out.transforms[v] = v.physical.sampled
	}
	for key := range d.bools {
		v := m.inputIdentity(key)
		out.bools[v] = v.scalar.boolean
	}
	for key, v := range d.data {

		out.data[key] = v
		if v.physical != nil {
			out.data[key] = m.transformData(v.physical).prepared
		}
	}
	for key, v := range d.xyz {
		found := false
		for original, copy := range m.data {
			if &original.value == key && original.xyz == v {
				out.xyz[&copy.value] = copy.xyz
				found = true
				break
			}
		}
		if !found {
			return nil, nil, unsupportedCurrent("Select delta XYZ observation lost its physical Data alias")
		}
	}
	if d.pathChanged {

		out.oldPath = out.tool.resourcePath
		out.path = m.kfmString(d.path)
	}
	out.stores.desiredReached, out.stores.desired = d.stores.desiredReached, d.stores.desired
	out.stores.dirtyReached = d.stores.dirtyReached
	for _, r := range d.stores.registrations {
		if r == nil {
			return nil, nil, unsupportedCurrent("Select delta has a NULL registration")
		}
		v := *r
		out.stores.registrations = append(out.stores.registrations, &v)
	}
	for b := range d.stores.blends {
		if m.blends[b] == nil {
			return nil, nil, unsupportedCurrent("Select delta lost a reached Blend")
		}
		out.stores.blends[m.blends[b]] = true
	}
	for c := range d.stores.controllers {
		if m.controllers[c] == nil {
			return nil, nil, unsupportedCurrent("Select delta lost a reached controller")
		}
		out.stores.controllers[m.controllers[c]] = true
	}
	for av, flags := range d.stores.selective {
		out.stores.selective[m.av(av)] = flags
	}
	if m.issue != nil {
		return nil, nil, m.issue
	}
	if m.compacts.issue != nil {
		return nil, nil, m.compacts.issue
	}
	return out, line, nil
}

func (d *currentActorSelectDelta) requireApply(a *CurrentActor) error {
	if d.tool == nil || a.physicalKFM.value != d.tool || a.physicalKFM.pendingRetain ||
		!d.tool.life.snapshot || d.tool.life.terminal || !d.tool.loaded || d.tool.resourceQuery != nil {
		return unsupportedCurrent("Plot graph apply lost its exact completed KFM Tool receiver")
	}
	if d.actor != a || !slices.Equal(a.sequences, d.baseSequences) || !slices.Equal(a.sequenceOwners, d.baseOwners) ||
		!maps.Equal(a.controllers, d.baseControllers) || a.loaded.count != len(d.baseLoaded) ||
		a.palette != d.palette || !slices.Equal(a.palette.buckets, d.basePaletteBuckets) ||
		a.nextRegistration != d.registrationBase {
		return unsupportedCurrent("Plot graph apply reached a changed manager, loaded table, Palette or registration base")
	}
	for id, s := range d.baseLoaded {
		if a.loaded.get(id) != s {
			return unsupportedCurrent("Plot graph apply lost an existing loaded allocation")
		}
	}
	for _, s := range d.added {
		if s == nil || a.loaded.get(s.id) != nil || s.manager != a.currentActorManager || s.physical == nil || !s.physical.life.snapshot {
			return unsupportedCurrent("Plot graph apply cannot install its new detached Sequence")
		}
	}
	if d.pathChanged && (d.tool.resourcePath != d.oldPath || d.oldPath.present &&
		(d.oldPath.released || d.oldPath.buffer != nil && d.oldPath.buffer.released)) {
		return unsupportedCurrent("Plot graph apply lost its previous KFM resource buffer")
	}
	for _, r := range d.stores.registrations {
		if r.id <= d.registrationBase || r.id > d.nextRegistration || int(r.slot) < len(a.registrations) && a.registrations[r.slot] != nil {
			return unsupportedCurrent("Plot graph apply would replace an existing registration")
		}
	}
	for c, edge := range d.headers {
		if c == nil || !c.life.snapshot || c.life.terminal ||
			edge.multiTargets != nil && (c.multi == nil || len(c.multi.targets) != len(edge.multiTargets)) {
			return unsupportedCurrent("Plot graph apply lost its retained controller allocation")
		}
	}
	return nil
}

func (d *currentActorSelectDelta) apply() {
	a := d.actor
	for slot, value := range d.ownerStores {
		slot.slot = value
	}
	a.sequences, a.sequenceOwners, a.sequenceNames = d.sequences, d.owners, d.names
	for _, s := range d.added {
		a.loaded.set(s)
	}
	a.controllers, a.chains, a.removed = d.controllers, d.chains, d.removed
	for p, targets := range d.producers {
		p.targets = targets
	}
	for av, head := range d.heads {
		av.controller = head
	}
	for c, edge := range d.headers {
		c.next, c.target = edge.next, edge.target
		if edge.multiTargets != nil {
			copy(c.multi.targets, edge.multiTargets)
		}
	}
	d.palette.buckets, d.palette.count = d.paletteBuckets, d.paletteCount
	if len(d.transforms) != 0 {
		if a.transforms == nil {
			a.transforms = make(currentKFTransforms)
		}
		maps.Copy(a.transforms, d.transforms)
	}
	if len(d.bools) != 0 {
		if a.bools == nil {
			a.bools = make(currentKFBools)
		}
		maps.Copy(a.bools, d.bools)
	}
	if len(d.data) != 0 {
		if a.transformData == nil {
			a.transformData = make(currentTransformDataBank)
		}
		maps.Copy(a.transformData, d.data)
	}
	if len(d.xyz) != 0 {
		if a.transformXYZ == nil {
			a.transformXYZ = make(currentXYZBank)
		}
		maps.Copy(a.transformXYZ, d.xyz)
	}
	if d.pathChanged {
		if d.oldPath.buffer != nil {
			d.oldPath.buffer.released = true
		}
		a.physicalKFM.value.resourcePath = d.path
	}
	for _, r := range d.stores.registrations {
		for len(a.registrations) <= int(r.slot) {
			a.registrations = append(a.registrations, nil)
		}
		a.registrations[r.slot] = r
	}
	if len(d.stores.registrations) != 0 {
		a.nextRegistration = d.nextRegistration
	}
	for b := range d.stores.blends {
		b.flags |= 1
	}
	for c := range d.stores.controllers {
		c.clock.Flags |= 0x20
	}
	for av, value := range d.stores.selective {
		av.flags = av.flags&^uint16(0x1e) | value
	}
	if d.stores.desiredReached {
		a.desired = d.stores.desired
	}
	if d.stores.dirtyReached {
		a.callbacksDirty = true
	}
}
