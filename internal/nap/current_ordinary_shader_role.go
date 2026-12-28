// SPDX-License-Identifier: MIT
package nap

type CurrentOrdinaryShaderRoleRow struct {
	Rigid          *CurrentRigidDrawObservation
	LegacyParticle *CurrentLegacyParticleDrawObservation
	Particle       *CurrentParticleDrawObservation
	Generated      *CurrentGeneratedGeometryDrawObservation
}

func (row CurrentOrdinaryShaderRoleRow) base() *currentDrawObservation {
	if row.Rigid != nil && row.LegacyParticle == nil && row.Particle == nil && row.Generated == nil {
		return &row.Rigid.currentDrawObservation
	}
	if row.LegacyParticle != nil && row.Rigid == nil && row.Particle == nil && row.Generated == nil {
		return &row.LegacyParticle.draw
	}
	if row.Particle != nil && row.Rigid == nil && row.LegacyParticle == nil && row.Generated == nil {
		return &row.Particle.draw
	}
	if row.Generated != nil && row.Rigid == nil && row.LegacyParticle == nil && row.Particle == nil {
		return &row.Generated.currentDrawObservation
	}
	return nil
}

type CurrentOrdinaryShaderRoleOutcome struct {
	Snapshot   *CurrentTree
	Parameters *CurrentShaderParameterObservation
	TailError  error
}

type currentOrdinaryShaderRoleCapture struct {
	projection         CurrentCullProjection
	capture            func(CurrentDrawObject) (CurrentOrdinaryShaderRoleRow, CurrentRigidDrawClass, error)
	walked             bool
	full               bool
	stopped            bool
	visited            int
	family             CurrentRigidDrawClass
	tail               error
	failure            error
	clones             int
	active             bool
	item               CurrentDrawObject
	registered         CurrentOrdinaryShaderRoleRow
	count              int
	pendingBaseSampler CurrentOrdinaryBaseSamplerInput
	pendingBaseItem    CurrentDrawObject
	pendingBaseSet     bool
	pendingGlowSampler *CurrentOrdinaryBaseSamplerInput
}

func (c *currentOrdinaryShaderRoleCapture) fail(err error) error {
	c.clearPendingBaseSampler()
	if c.failure == nil {
		c.failure = err
	}
	return c.failure
}

func (c *currentOrdinaryShaderRoleCapture) close() {
	c.clearPendingBaseSampler()
	c.capture = nil
	c.projection = CurrentCullProjection{}
	c.active = false
	c.item = CurrentDrawObject{}
	c.registered = CurrentOrdinaryShaderRoleRow{}
}

func (r CurrentShaderDrawRole) ordinaryCapture() *currentOrdinaryShaderRoleCapture {
	if r.state == nil || r.state.parameters == nil || r.state.parameters.request == nil {
		return nil
	}
	return r.state.parameters.request.ordinary
}

func (c *currentOrdinaryShaderRoleCapture) walk(projection CurrentCullProjection, visit func(CurrentDrawObject) error) error {
	if c.walked || projection != c.projection {
		return c.fail(unsupportedCurrent("ordinary shader publication requires its one exact cull walk"))
	}
	c.walked = true
	for index := 0; index < projection.Len(); index++ {
		item, err := projection.Row(index)
		if err != nil {
			return c.fail(err)
		}
		if err := visit(item); err != nil {
			return c.fail(err)
		}
		c.visited++
		if c.stopped {
			return nil
		}
	}
	c.full = true
	return nil
}

func (c *currentOrdinaryShaderRoleCapture) captureItem(tree *CurrentTree, item CurrentDrawObject) error {
	defer c.clearPendingBaseSampler()
	if c.failure != nil {
		return c.failure
	}
	if c.family != 0 {
		return nil
	}
	if c.active || c.capture == nil || c.stopped {
		return c.fail(unsupportedCurrent("ordinary shader capture is closed, nested or already stopped"))
	}
	c.active, c.item = true, item
	c.registered, c.count = CurrentOrdinaryShaderRoleRow{}, 0
	defer func() {
		c.active = false
		c.item = CurrentDrawObject{}
		c.registered = CurrentOrdinaryShaderRoleRow{}
	}()
	row, family, err := c.capture(item)
	if c.failure != nil {
		return c.failure
	}
	if err != nil {
		if row != (CurrentOrdinaryShaderRoleRow{}) || family != 0 || c.count != 0 {
			return c.fail(unsupportedCurrent("ordinary capture tail also returned or constructed a completed row"))
		}
		c.tail, c.stopped = err, true
		return nil
	}
	if family != 0 {
		if row != (CurrentOrdinaryShaderRoleRow{}) || c.count != 0 {
			return c.fail(unsupportedCurrent("ordinary known-family boundary also constructed a packet row"))
		}
		switch family {
		case CurrentRigidDrawDefaultSkin, CurrentRigidDrawSkin, CurrentRigidDrawNamed,
			CurrentRigidDrawParticles, CurrentRigidDrawGenerated:
		default:
			return c.fail(unsupportedCurrent("ordinary shader capture returned an unknown legacy family"))
		}
		actual, err := tree.ClassifyCurrentRigidDraw(item)
		if err != nil {
			return c.fail(err)
		}
		if actual != family {
			return c.fail(unsupportedCurrent("ordinary shader legacy family differs from its reached physical occurrence"))
		}
		c.family = family
		return nil
	}
	if c.count != 1 || row.base() == nil || row != c.registered {
		return c.fail(unsupportedCurrent("ordinary shader packet requires its exact completed capture constructor"))
	}
	return nil
}

func (s *CurrentTree) captureOrdinaryShaderRoleRow(row CurrentOrdinaryShaderRoleRow) {
	if s == nil || s.plotCloneRequest == nil || s.plotCloneRequest.ordinary == nil {
		return
	}
	c := s.plotCloneRequest.ordinary
	base := row.base()
	if !c.active || base == nil || c.count != 0 || base.occurrence != c.item {
		c.fail(unsupportedCurrent("ordinary shader capture constructor is outside its exact single occurrence"))
		return
	}
	if err := c.item.cull.validateItem(s, c.item); err != nil {
		c.fail(err)
		return
	}
	if err := c.captureBaseSampler(base); err != nil {
		c.fail(err)
		return
	}
	c.registered, c.count = row, 1
}

func (s *CurrentTree) SnapshotOrdinaryShaderDrawRole(
	projection CurrentCullProjection,
	execute func(CurrentShaderParameterRequest) (*CurrentShaderParameterResult, error),
	capture func(CurrentDrawObject) (CurrentOrdinaryShaderRoleRow, CurrentRigidDrawClass, error),
	clone func() (*CurrentTree, error),
) (CurrentOrdinaryShaderRoleOutcome, error) {
	var zero CurrentOrdinaryShaderRoleOutcome
	if execute == nil || capture == nil || projection.IsZero() || projection.Len() == 0 {
		return zero, unsupportedCurrent("ordinary shader publication requires its nonempty cull, renderer and capture")
	}
	if err := projection.validateTree(s); err != nil {
		return zero, err
	}
	call := s.ordinaryCull
	if call == nil || call.projection != projection || !call.active || !call.complete {
		return zero, unsupportedCurrent("ordinary shader publication requires its exact active full cull output")
	}
	root := call.root
	if err := s.beginCullShaderRole(root); err != nil {
		return zero, err
	}
	call.ordinaryShaderClaim = true
	proof := s.beginPublicationClone(false)
	if proof == nil {
		return zero, unsupportedCurrent("ordinary shader publication already has an active proof")
	}
	c := &currentOrdinaryShaderRoleCapture{projection: projection, capture: capture}
	proof.ordinary = c
	defer func() {
		c.close()
		proof.ordinary = nil
		s.plotCloneRequest = nil
	}()
	request := &currentShaderParameterRequestState{tree: s, root: root, request: proof}
	defer request.close()
	result, err := execute(CurrentShaderParameterRequest{state: request})
	if err != nil {
		return zero, err
	}
	if !request.applied || !request.closed || request.result == nil || result != request.result ||
		result.request != proof || result.consumed {
		return zero, unsupportedCurrent("ordinary shader publication requires its actual completed renderer reply")
	}
	if c.failure != nil {
		return zero, c.failure
	}
	if !c.walked || !c.full && !c.stopped || c.full && c.visited != projection.Len() ||
		c.stopped && (c.tail == nil || c.family != 0 || c.visited < 1 || c.visited > projection.Len()) {
		return zero, unsupportedCurrent("ordinary shader publication lacks its completed or capture-stopped cursor")
	}
	if c.clones != 0 || proof.clones != 0 {
		return zero, unsupportedCurrent("ordinary shader publication reached an incidental early Clone")
	}
	result.consumed = true
	proof.enabled = true
	c.capture = nil
	if c.family == 0 {
		if err := s.completeCullPublication(projection, nil); err != nil {
			return zero, err
		}
		return CurrentOrdinaryShaderRoleOutcome{TailError: c.tail}, nil
	}
	if !c.full || c.stopped || clone == nil {
		return zero, unsupportedCurrent("ordinary known family requires its full cursor and one direct Clone")
	}
	snapshot, err := clone()
	if err != nil {
		return zero, err
	}
	if c.failure != nil {
		return zero, c.failure
	}
	if c.clones != 1 || proof.clones != 1 || !snapshot.consumePublicationClone(proof) {
		return zero, unsupportedCurrent("ordinary shader publication requires its single direct CURRENT clone")
	}
	if snapshot == s || snapshot.root != s.root || len(snapshot.nodes) != len(s.nodes) ||
		!snapshot.valid(root) || !snapshot.nodes[root].effectSnapshot {
		return zero, unsupportedCurrent("ordinary shader publication did not receive its detached CURRENT tree")
	}
	if err := s.bindCullPublication(root, snapshot); err != nil {
		return zero, err
	}
	return CurrentOrdinaryShaderRoleOutcome{Snapshot: snapshot, Parameters: &CurrentShaderParameterObservation{
		role: snapshot, root: root, entries: result.entries, sealed: true,
	}}, nil
}
