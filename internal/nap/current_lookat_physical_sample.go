// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *currentTransformInterpolator) requirePhysicalLookAt() error {
	if p == nil || p.life.kind != "NiLookAtInterpolator" || p.life.terminal || !p.loaded ||
		p.lookAt == nil || p.lookAt.state.physical != p || p.lookAt.state.source == nil ||
		p.lookAt.namePending || p.lookAt.snapshotAimMissing || p.sampled != nil || p.data != nil || p.compact != nil {
		return unsupportedCurrent("physical LookAt lacks its completed sole state")
	}
	if p.life.snapshot && p.life.references != 0 {
		return unsupportedCurrent("snapshot LookAt exports a native owner")
	}
	return nil
}

func (p *currentTransformInterpolator) projectLookAtTarget(tree *CurrentTree) {
	if p == nil || p.lookAt == nil {
		return
	}
	p.lookAt.state.target = -1
	if tree == nil || p.lookAt.aim == nil {
		return
	}
	for id, node := range tree.nodes {
		if node == p.lookAt.aim {
			p.lookAt.state.target = id
			return
		}
	}
}

func (p *currentTransformInterpolator) prepareLookAtChildren() error {
	if err := p.requirePhysicalLookAt(); err != nil {
		return err
	}
	if p.life.snapshot {
		return unsupportedCurrent("snapshot LookAt cannot run live child admission")
	}
	for j := range p.lookAt.children {
		slot := &p.lookAt.children[j]
		if slot.pendingRetain || !currentLookAtChildKind(slot.value, j) {
			return unsupportedCurrent("physical LookAt child admission has an unfinished/foreign slot")
		}
		if child := slot.value.point3; child != nil {
			if err := child.preparePhysicalPoint3Sampler(); err != nil {
				return err
			}
		}
		if child := slot.value.scalar; child != nil {
			if err := child.prepare(); err != nil {
				return err
			}
		}
	}
	return nil
}

func requireLookAtFloat(p *currentScalarInterpolator, snapshot bool) error {
	if p == nil || p.floating == nil || p.life.snapshot != snapshot {
		return unsupportedCurrent("LookAt Float slot has a foreign physical input")
	}
	if !snapshot {
		return p.prepare()
	}
	if p.compact == nil {
		return requireSnapshotTextureFloat(p)
	}
	return requireSnapshotPhysicalCompactFloat(p, "LookAt")
}

type currentLookAtTargetContext struct {
	tree     *CurrentTree
	target   *plotCurrentAV
	snapshot bool
	parent   *plotCurrentAV
	parentID int
}

func (c *currentLookAtTargetContext) captureParent() error {
	if err := requireCurrentPhysicalTransformTarget(c.target, c.tree, c.snapshot); err != nil {
		return err
	}
	id := c.target.parent
	c.parentID, c.parent = id, nil
	if id >= 0 && id < len(c.tree.nodes) {
		c.parent = c.tree.nodes[id]
	}
	return nil
}

func (c *currentLookAtTargetContext) localTranslation() NIFVec3 {

	return rawPlotTransform(c.target.local).Translation
}

func (c *currentLookAtTargetContext) parentWorld() (*NIFTransformRaw, error) {
	if c.parentID < 0 {
		return nil, nil
	}

	if c.tree == nil || c.parentID >= len(c.tree.nodes) || c.parent == nil || c.tree.nodes[c.parentID] != c.parent {
		return nil, unsupportedCurrent("LookAt reached an unavailable or foreign captured Parent")
	}
	if c.snapshot {
		if !c.parent.effectSnapshot || c.parent.effectLifetime != nil {
			return nil, unsupportedCurrent("snapshot LookAt reached a native captured Parent")
		}
	} else if c.parent.effectSnapshot || c.parent.effectLifetime == nil ||
		c.parent.effectLifetime.terminal || c.parent.effectLifetime.retired {
		return nil, unsupportedCurrent("LookAt reached a detached or retired captured Parent")
	}
	world := rawPlotTransform(c.parent.world)
	return &world, nil
}

func (p *currentTransformInterpolator) samplePhysicalLookAtAtTarget(at float32, target *plotCurrentAV, tree *CurrentTree, out *KFTransform) (bool, error) {
	if p == nil || p.lookAt == nil || !p.lookAt.state.bound {
		return false, unsupportedCurrent("ordinary physical LookAt lacks its existing bound state")
	}
	context := currentLookAtTargetContext{tree: tree, target: target, snapshot: p.life.snapshot, parentID: -1}
	return p.samplePhysicalLookAtWithTargetContext(at, NIFVec3{}, nil, out, &context)
}

func (p *currentTransformInterpolator) samplePhysicalLookAt(at float32, owner NIFVec3, parent *NIFTransformRaw, out *KFTransform) (bool, error) {
	return p.samplePhysicalLookAtWithTargetContext(at, owner, parent, out, nil)
}

func (p *currentTransformInterpolator) samplePhysicalLookAtWithTargetContext(at float32, owner NIFVec3, parent *NIFTransformRaw, out *KFTransform, context *currentLookAtTargetContext) (bool, error) {
	if err := p.requirePhysicalLookAt(); err != nil {
		return false, err
	}
	v := p.lookAt
	var aim *NIFVec3
	if node := v.aim; node != nil {
		if node.replaced || node.effectSnapshot != p.life.snapshot ||
			(!p.life.snapshot && (node.effectLifetime == nil || node.effectLifetime.terminal)) ||
			(p.life.snapshot && node.effectLifetime != nil) {
			return false, unsupportedCurrent("LookAt Aim lacks its actual live or detached AV receiver")
		}

		world := rawPlotTransform(node.world)
		aim = &world.Translation
	}
	inputs := currentLookAtInputs{
		target: context,
		point: func(_ int32, time float32) ([3]float32, bool, error) {
			slot := &v.children[0]
			child := slot.value.point3
			if slot.pendingRetain || !currentLookAtChildKind(slot.value, 0) || child == nil ||
				child.life.snapshot != p.life.snapshot {
				return [3]float32{}, false, unsupportedCurrent("LookAt Translation lost its physical owning slot")
			}
			var err error
			if p.life.snapshot {
				err = requireSnapshotPoint3Sampler(child)
			} else {
				err = child.preparePhysicalPoint3Sampler()
			}
			if err != nil {
				return [3]float32{}, false, err
			}
			return child.sampled.sample(time)
		},
	}
	scalar := func(slot int, time float32) (float32, bool, error) {
		input := &v.children[slot]
		if input.pendingRetain || !currentLookAtChildKind(input.value, slot) {
			return 0, false, unsupportedCurrent("LookAt scalar lost its physical owning slot")
		}
		child := input.value.scalar
		if err := requireLookAtFloat(child, p.life.snapshot); err != nil {
			return 0, false, err
		}
		return child.floating.sample(time)
	}
	inputs.roll = func(time float32) (float32, bool, error) { return scalar(1, time) }
	inputs.scale = func(time float32) (float32, bool, error) { return scalar(2, time) }
	return v.state.sampleWithInputs(at, owner, parent, aim, out, inputs)
}

func preparePhysicalSequenceLookAt(track *trackBinding) error {
	if track == nil {
		return errors.New("physical LookAt lacks its actual controlled-input identity")
	}
	p := track.physicalInput.interpolator
	if p == nil || track.physicalInput != (currentSequenceReference{interpolator: p}) || track.sourceInput.physical != p {
		return errors.New("physical LookAt lacks its actual controlled-input identity")
	}
	if err := p.prepareLookAtChildren(); err != nil {
		return err
	}
	track.lookAt = p.lookAt.state.source
	return nil
}

func (a *CurrentActor) admitPhysicalSequenceLookAt(track *trackBinding) error {
	if err := preparePhysicalSequenceLookAt(track); err != nil {
		return err
	}
	p := track.physicalInput.interpolator
	if a.lookAts == nil {
		a.lookAts = make(currentKFLookAts)
	}
	a.lookAts[track.sourceInput] = &p.lookAt.state
	for _, slot := range p.lookAt.children {
		if child := slot.value.point3; child != nil {
			if a.points == nil {
				a.points = make(currentKFPoints)
			}
			a.points[currentKFInputIdentity{file: track.sourceInput.file, record: int32(child.record), point3: child}] = child.sampled
		}
		if child := slot.value.scalar; child != nil {
			if a.floats == nil {
				a.floats = make(currentKFFloats)
			}
			a.floats[currentKFInputIdentity{file: track.sourceInput.file, record: int32(child.record), scalar: child}] = child.floating
		}
	}
	return nil
}

func (p *currentTransformInterpolator) bindLookAtPlayback(playback *InlinePlayback, ch *inlineChannel) error {
	if playback == nil || ch == nil || ch.lookAtInput == nil || ch.physicalController == nil || ch.physicalController.input != p {
		return unsupportedCurrent("physical LookAt playback lacks its actual owning controller")
	}
	if err := p.prepareLookAtChildren(); err != nil {
		return err
	}
	p.rebindLookAtPlayback(playback, ch)
	p.lookAt.state.bound = true
	return nil
}

func (p *currentTransformInterpolator) rebindLookAtPlayback(playback *InlinePlayback, ch *inlineChannel) {
	if p == nil || p.lookAt == nil || playback == nil || ch == nil {
		return
	}
	if playback.lookAts == nil {
		playback.lookAts = make(map[int32]*currentLookAtState)
	}
	playback.lookAts[int32(p.record)] = &p.lookAt.state
	view := &currentLookAtSource{input: p.lookAt.state.source}
	if child := p.lookAt.children[0].value.point3; child != nil {
		view.translation = child.sampled.source
		if playback.points == nil {
			playback.points = make(map[int32]*currentPoint3State)
		}
		playback.points[int32(child.record)] = child.sampled
	}
	for j, field := range []**currentFloatSource{&view.roll, &view.scale} {
		if child := p.lookAt.children[j+1].value.scalar; child != nil {
			*field = child.floating.source
			if playback.floats == nil {
				playback.floats = make(map[int32]*currentFloatState)
			}
			playback.floats[int32(child.record)] = child.floating
		}
	}

	ch.lookAtInput = view
}

func samplePhysicalSequenceTransformAtOwner(track *trackBinding, at float32, owner *plotCurrentAV) (KFTransform, bool, error) {
	out := currentBlendInvalidTransform()
	valid, err := samplePhysicalSequenceTransformAtOwnerInto(track, at, owner, &out)
	return out, valid, err
}

func samplePhysicalSequenceTransformAtOwnerInto(track *trackBinding, at float32, owner *plotCurrentAV, out *KFTransform) (bool, error) {
	if out == nil {
		return false, errors.New("physical Multi lacks its caller output")
	}
	if track != nil && track.physicalInput.interpolator != nil && track.physicalInput.interpolator.path != nil {
		return samplePhysicalSequencePath(track, at, owner, out)
	}
	if track == nil || track.physicalInput.interpolator == nil || track.physicalInput.interpolator.lookAt == nil {
		return samplePhysicalSequenceTransformInto(track, at, out)
	}
	p := track.physicalInput.interpolator
	if track.sourceInput.physical != p || track.physicalInput != (currentSequenceReference{interpolator: p}) ||
		!p.lookAt.state.bound || owner == nil || owner.origin == nil || owner.origin.tree == nil ||
		owner.replaced || owner.effectSnapshot != p.life.snapshot ||
		(!p.life.snapshot && (owner.effectLifetime == nil || owner.effectLifetime.terminal)) {
		return false, unsupportedCurrent("physical LookAt Multi lacks its actual input/owner")
	}
	local := rawPlotTransform(owner.local)
	var parent *NIFTransformRaw
	if owner.parent >= 0 {
		tree := owner.origin.tree
		if !tree.valid(owner.parent) {
			return false, errors.New("physical LookAt parent is unavailable")
		}
		world := rawPlotTransform(tree.nodes[owner.parent].world)
		parent = &world
	}
	return p.samplePhysicalLookAt(at, local.Translation, parent, out)
}
