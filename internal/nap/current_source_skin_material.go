// SPDX-License-Identifier: MIT
package nap

func (e CurrentSourceDrawMaterial) CaptureSkinSurface(pose *Pose, index int, skin CurrentSkinRendererBorrow) (RestShape, error) {
	if err := e.beginCapture(); err != nil {
		return RestShape{}, err
	}
	s := e.state
	if s.item.Particle || s.item.LegacyParticle || pose == nil || pose.current == nil ||
		pose.current.tree != s.tree || !pose.current.rawShaderDraw || pose.current.cullBound != s.item.cull ||
		pose.current.root != s.item.View.Root || pose.current.space != s.item.View.Space ||
		pose.current.importIndex != s.item.View.Import || index < 0 || index >= len(pose.Shapes) ||
		pose.Shapes[index].Object != uint32(s.item.Object) {
		return RestShape{}, e.fail(unsupportedCurrent("SOURCE Skin material requires its already observed exact Pose occurrence"))
	}
	if err := pose.current.cull.CheckRow(index, s.item); err != nil {
		return RestShape{}, e.fail(err)
	}
	family, err := s.tree.ClassifyCurrentRigidDraw(s.item)
	if err != nil {
		return RestShape{}, e.fail(err)
	}
	if family != CurrentRigidDrawDefaultSkin {
		return RestShape{}, e.fail(unsupportedCurrent("SOURCE Skin material requires its physical B8 and literal NULL BC"))
	}
	actual := currentSkinRendererBorrow(s.node.geometry.skin.current)
	if !skin.SameOwner(actual) {
		return RestShape{}, e.fail(unsupportedCurrent("SOURCE Skin material differs from its reached physical B8"))
	}
	if err := skin.Admit(); err != nil {
		return RestShape{}, e.fail(err)
	}
	s.skin = skin
	memo := &currentPropertyObservationMemo{textures: new(currentSourceTextureMemo)}
	shape, err := captureCurrentDefaultDrawShape(pose.Shapes[index], s.node, memo)
	if err != nil {
		return RestShape{}, e.fail(err)
	}
	e.rememberSurface(shape, nil, true)
	return shape, nil
}

func (e CurrentSourceDrawMaterial) checkSkinOwner() error {
	s := e.state
	n := s.node
	current := n.geometry.skin
	if n.shader != nil || n.geometry.skinPendingRetain || current == nil ||
		n.skin == nil || current.identity != n.skin || s.tree.skins[n.skin] != current ||
		!s.skin.SameOwner(currentSkinRendererBorrow(current.current)) {
		return unsupportedCurrent("SOURCE Skin material changed its physical B8 or NULL BC branch")
	}
	return s.skin.Admit()
}
