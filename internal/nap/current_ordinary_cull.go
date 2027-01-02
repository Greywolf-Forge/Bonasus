// SPDX-License-Identifier: MIT
package nap

import "math"

type CurrentCullCamera struct {
	view                 CurrentShaderDrawCamera
	known                bool
	lodAdjust            float32
	forceLevel           int32
	lodKnown, forceKnown bool
}

func OrdinaryCurrentCullCamera(view CurrentShaderDrawCamera) CurrentCullCamera {
	return CurrentCullCamera{view: view, known: true, lodAdjust: 1, forceLevel: -1, lodKnown: true, forceKnown: true}
}

type currentCullMarker struct{ identity byte }
type currentCullNamespace struct{ identity byte }
type currentCullBorrow struct {
	tree   *CurrentTree
	node   *plotCurrentAV
	object int
}

type CurrentCullPass struct {
	*currentCullState
}

type currentCullState struct {
	tree                                *CurrentTree
	root                                int
	camera                              CurrentCullCamera
	rows                                []currentCullBorrow
	projection                          CurrentCullProjection
	active, complete                    bool
	roleStarted, roleEntered, published bool
	ordinaryShaderClaim                 bool
	sourceMaterial                      *currentSourceDrawMaterialState
	snapshotClone                       *plotCurrentCloneRequest
}

func (s *CurrentTree) WithOrdinaryCull(root int, camera CurrentCullCamera, model func(int, float32, bool) error, consume func(*CurrentCullPass) error) error {
	if s == nil || !s.valid(root) || model == nil || consume == nil || s.ordinaryCull != nil || s.cullPublication != nil || s.nodes[root].effectSnapshot {
		return unsupportedCurrent("ordinary cull requires one live root, model receiver and synchronous call")
	}
	state := &currentCullState{tree: s, root: root, camera: camera, active: true}
	p := &CurrentCullPass{currentCullState: state}
	s.ordinaryCull = state
	defer func() {
		s.ordinaryCull = nil
		*state = currentCullState{}
	}()
	if err := p.cull(s, root, model); err != nil {
		return err
	}
	if err := p.seal(); err != nil {
		return err
	}

	return consume(p)
}

func (p *CurrentCullPass) cull(s *CurrentTree, object int, model func(int, float32, bool) error) error {
	if s == nil || !s.valid(object) {
		return unsupportedCurrent("ordinary cull reached an unavailable AV")
	}
	n := s.nodes[object]
	if n.flags&1 != 0 {
		return nil
	}
	return p.dispatch(s, object, model)
}

func (p *CurrentCullPass) dispatch(s *CurrentTree, object int, model func(int, float32, bool) error) error {
	if s == nil || !s.valid(object) {
		return unsupportedCurrent("ordinary +70 has no actual AV namespace")
	}
	n := s.nodes[object]
	life, err := currentAVLifetimeOf(n)
	if err != nil {
		return err
	}
	if n.effectSnapshot || n.replaced || life.terminal || life.references == 0 || currentAVNamespace(n) != s || n.record == nil {
		return unsupportedCurrent("ordinary +70 requires its live owned typed AV")
	}
	switch n.record.Type {
	case "NiNode", "FxWidget", "FxButton", "FxRadioButton":
		return p.node(s, n, model)
	case "NiSortAdjustNode":
		return p.sortAdjust(s, n, model)
	case "NiBillboardNode":
		if !p.camera.known {
			return unsupportedCurrent("billboard culling requires a scene camera")
		}
		camera := NIFTransformRaw{
			Scale: 1, Rotation: p.camera.view.Basis,
			Translation: NIFVec3{X: p.camera.view.Eye[0], Y: p.camera.view.Eye[1], Z: p.camera.view.Eye[2]},
		}
		if err := s.updateCurrentBillboardFacing(object, camera); err != nil {
			return err
		}
		return p.node(s, n, model)
	case "NiSwitchNode":
		return p.selected(s, n, model)
	case "NiLODNode":
		if err := n.selectCurrentRange(p.camera); err != nil {
			return err
		}
		return p.selected(s, n, model)
	case "NiTriShape", "NiTriStrips", "NiLines", "NiParticles", "NiAutoNormalParticles", "NiRotatingParticles", "NiParticleSystem":

		p.rows = append(p.rows, currentCullBorrow{tree: s, node: n, object: object})
		return nil
	case "NiParticleMeshes":
		ref, err := n.legacyMeshStateReceiver()
		if err != nil {
			return err
		}
		tree, child, err := ref.Resolve()
		if err != nil {
			return err
		}
		return p.dispatch(tree, child, model)
	case "NiMeshParticleSystem":
		if n.geometry == nil || n.geometry.particleData == nil {
			return unsupportedCurrent("mesh culling requires system data")
		}
		members, err := n.geometry.particleData.Borrow().Members()
		if err != nil {
			return err
		}
		receiver, ok := members.(CurrentParticleEffectsMembers)
		if !ok {
			return unsupportedCurrent("mesh culling requires a mesh node")
		}
		ref, err := receiver.ParticleEffectsNode()
		if err != nil {
			return err
		}
		tree, child, err := ref.Resolve()
		if err != nil {
			return err
		}
		return p.dispatch(tree, child, model)
	case "NiCamera", "NiAmbientLight", "NiDirectionalLight", "NiPointLight", "NiSpotLight", "NiTextureEffect":
		return nil
	default:
		return unsupportedCurrent("ordinary cull has no qualified +70 for %s", n.record.Type)
	}
}

func (p *CurrentCullPass) node(s *CurrentTree, n *plotCurrentAV, model func(int, float32, bool) error) error {
	if n.bound.Radius == 0 {
		return nil
	}
	for slot := 0; ; slot++ {
		count, err := currentAVChildSlotCount(n)
		if err != nil {
			return err
		}
		if slot >= count {
			return nil
		}
		child := n.children[slot]
		if child < 0 {
			continue
		}
		if _, err := currentAVChild(n, child); err != nil {
			return err
		}
		if err := p.cull(s, child, model); err != nil {
			return err
		}
	}
}

func (p *CurrentCullPass) selected(s *CurrentTree, n *plotCurrentAV, model func(int, float32, bool) error) error {
	if err := n.liveCurrentSwitch(); err != nil {
		return err
	}
	if err := n.checkCurrentSwitchSelection(); err != nil {
		return err
	}
	child := n.selectedChild()
	if child < 0 {
		return nil
	}
	sw := n.switchState
	if sw.selected >= len(sw.stamps) {
		return unsupportedCurrent("switch has no selection stamp")
	}
	if sw.stamps[sw.selected] != sw.generation {
		sw.stamps[sw.selected] = sw.generation
		if s != p.tree {
			return unsupportedCurrent("foreign Switch model callback has no qualified owning receiver")
		}
		if err := model(child, sw.time, sw.flags&2 != 0); err != nil {
			return err
		}
	}
	return p.cull(s, child, model)
}

func (n *plotCurrentAV) selectCurrentRange(camera CurrentCullCamera) error {
	if n.lod == nil {
		return unsupportedCurrent("NiLOD cull lacks its derived bank")
	}
	if n.lod.dataRetainPending {
		return unsupportedCurrent("CURRENT NiLOD Data assignment still awaits its physical retain")
	}
	if !n.lod.enabled || n.lod.data == nil {
		return nil
	}
	selection, err := camera.chooseRange(n.lod.data)
	if err != nil {
		return err
	}
	if n.switchState == nil {
		return unsupportedCurrent("NiLOD cull lacks its inherited Switch bank")
	}
	n.switchState.selected = selection
	if !camera.forceKnown || camera.forceLevel != -1 {
		return unsupportedCurrent("NiLOD forced-level Data+48 is outside the ordinary unforced caller")
	}
	for n.switchState.selected >= 0 {
		count, err := currentAVChildSlotCount(n)
		if err != nil {
			return err
		}
		if n.switchState.selected < count && n.children[n.switchState.selected] >= 0 {
			break
		}
		n.switchState.selected--
	}
	return nil
}

func (c CurrentCullCamera) chooseRange(d *currentRangeLODData) (int, error) {

	if d == nil || d.life.terminal {
		return -1, unsupportedCurrent("range culling requires live data")
	}
	if !c.known || !c.lodKnown || !d.worldKnown {
		return -1, unsupportedCurrent("range culling requires a world center and camera LOD")
	}
	eye, r := c.view.Eye, c.view.Basis
	dx := currentX87Sub(float64(d.worldCenter.X), float64(eye[0]))
	dy := currentX87Sub(float64(d.worldCenter.Y), float64(eye[1]))
	dz := currentX87Sub(float64(d.worldCenter.Z), float64(eye[2]))
	z := currentX87Mul(dz, float64(r[6]))
	count := d.count
	y := currentX87Mul(dy, float64(r[3]))
	dot := currentX87Add(currentX87Add(z, y), currentX87Mul(dx, float64(r[0])))
	wide := currentX87Mul(dot, float64(c.lodAdjust))
	distance := float32(math.Abs(wide))
	if count == 0 {
		return -1, nil
	}
	allocation := d.allocation
	if allocation == nil || allocation.freed {
		return -1, unsupportedCurrent("range culling has no cached distance bands")
	}
	for index := uint32(0); index < count; index++ {
		if int(index) >= len(allocation.values) {
			return -1, unsupportedCurrent("range culling has no cached distance bands")
		}
		band := &allocation.values[index]
		if band.known&4 == 0 {
			return -1, unsupportedCurrent("near distance is unknown")
		}
		if band.worldNear <= distance {
			if band.known&8 == 0 {
				return -1, unsupportedCurrent("far distance is unknown")
			}
			if distance < band.worldFar {
				return int(index), nil
			}
		}
	}
	return -1, nil
}
