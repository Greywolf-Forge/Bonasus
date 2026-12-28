// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) SnapshotCullDraw(projection CurrentCullProjection, clone func() (*CurrentTree, error)) (*CurrentTree, error) {
	if clone == nil {
		return nil, unsupportedCurrent("ordinary cull snapshot requires its direct Clone callback")
	}
	if err := projection.validateTree(s); err != nil {
		return nil, err
	}
	p := s.ordinaryCull
	if p == nil || p.tree != s || !p.active || !p.complete || p.projection != projection ||
		p.published || p.roleStarted || p.snapshotClone != nil {
		return nil, unsupportedCurrent("ordinary cull snapshot is closed, partial or already reserved")
	}
	proof := s.beginPublicationClone(true)
	if proof == nil {
		return nil, unsupportedCurrent("ordinary cull snapshot already has an active publication call")
	}
	p.snapshotClone = proof
	defer func() { s.plotCloneRequest = nil }()
	snapshot, err := clone()
	if err != nil {
		return nil, err
	}
	if err := s.completeCullPublication(projection, snapshot); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (s *CurrentTree) completeCullPublication(projection CurrentCullProjection, snapshot *CurrentTree) error {
	if err := projection.validateTree(s); err != nil {
		return err
	}
	p := s.ordinaryCull
	if p == nil || p.projection != projection || p.published {
		return unsupportedCurrent("ordinary cull packet is closed, partial or already published")
	}
	if snapshot == nil {
		if p.snapshotClone != nil {
			return unsupportedCurrent("ordinary cull packet is reserved by its direct Clone")
		}
	} else {
		proof := p.snapshotClone
		if proof == nil || proof != s.plotCloneRequest || !proof.enabled || proof.capture != nil ||
			proof.clones != 1 || p.roleStarted || !snapshot.consumePublicationClone(proof) {
			return unsupportedCurrent("ordinary cull snapshot requires its single completed direct Clone")
		}
		if snapshot == s || snapshot.root != s.root || len(snapshot.nodes) != len(s.nodes) ||
			!snapshot.valid(p.root) || !snapshot.nodes[p.root].effectSnapshot || snapshot.cullPublication != nil {
			return unsupportedCurrent("ordinary cull snapshot did not receive its detached CURRENT tree")
		}
		if err := s.validateCullSnapshotRows(projection, snapshot); err != nil {
			return err
		}
	}
	p.published = true
	if snapshot != nil {
		snapshot.cullPublication = projection.descriptor.marker
		snapshot.cullPublicationSelf = snapshot
	}
	return nil
}

func (s *CurrentTree) validateCullSnapshotRows(projection CurrentCullProjection, snapshot *CurrentTree) error {
	for index := range projection.descriptor.rows {
		item, err := projection.Row(index)
		if err != nil {
			return err
		}
		if err := item.cull.validateItem(s, item); err != nil {
			return err
		}
		if !snapshot.valid(item.Object) || !snapshot.nodes[item.Object].effectSnapshot {
			return unsupportedCurrent("ordinary cull output is absent from its completed snapshot")
		}
		row := projection.descriptor.rows[index]
		if item.View.Import >= 0 && (item.View.Import >= len(snapshot.imports) || snapshot.imports[item.View.Import].Identity() != row.identity || snapshot.nodes[item.Object].currentDrawImport() != snapshot.imports[item.View.Import]) {
			return unsupportedCurrent("ordinary cull snapshot lost an output import identity")
		}
	}
	return nil
}
