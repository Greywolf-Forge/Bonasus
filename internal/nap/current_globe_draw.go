// SPDX-License-Identifier: MIT
package nap

type CurrentGlobeDrawPart uint8

const (
	CurrentGlobeDrawRoot CurrentGlobeDrawPart = iota
	CurrentGlobeDrawLand
	CurrentGlobeDrawCaps
	CurrentGlobeDrawClouds
)

func (g *CurrentGlobe) BorrowDrawAV(part CurrentGlobeDrawPart) (CurrentAVReference, error) {
	if err := g.physicalBytesAdmit(); err != nil {
		return CurrentAVReference{}, err
	}
	switch part {
	case CurrentGlobeDrawRoot:
		return g.rootOwner.Borrow(), nil
	case CurrentGlobeDrawLand:
		return g.landOwner.Borrow(), nil
	case CurrentGlobeDrawCaps:
		return g.capGroupOwner.Borrow(), nil
	case CurrentGlobeDrawClouds:
		return g.cloudsOwner.Borrow(), nil
	default:
		return CurrentAVReference{}, unsupportedCurrent("Globe Draw has no such physical member")
	}
}

func (g *CurrentGlobe) BorrowDrawLight() (CurrentEffectReference, error) {
	if err := g.physicalBytesAdmit(); err != nil {
		return CurrentEffectReference{}, err
	}
	return g.lightOwner.Borrow(), nil
}

func (g *CurrentGlobe) currentDrawEffect(ref CurrentEffectReference) (*CurrentTree, int, error) {
	tree, object, err := ref.Resolve()
	if err != nil {
		return nil, -1, err
	}
	n := ref.node
	if tree.observation || tree.effects != g.tree.effects || n.effectLifetime == nil ||
		n.effectLifetime.terminal || n.effectLifetime.retired {
		return nil, -1, unsupportedCurrent("Globe Draw requires its live process-owned effect")
	}
	return tree, object, nil
}

func (g *CurrentGlobe) currentDrawEngineLight(get func() (CurrentEffectReference, error)) (CurrentEffectReference, error) {
	if get == nil {
		return CurrentEffectReference{}, unsupportedCurrent("Globe Draw needs the reached Engine AC light owner")
	}
	ref, err := get()
	if err != nil {
		return CurrentEffectReference{}, err
	}
	if _, _, err = g.currentDrawEffect(ref); err != nil {
		return CurrentEffectReference{}, err
	}
	return ref, nil
}

func (g *CurrentGlobe) currentDrawSavedRotation() ([9]float32, error) {
	if err := g.physicalBytesAdmit(); err != nil {
		return [9]float32{}, err
	}
	if !g.drawLightRotationKnown {
		return [9]float32{}, unsupportedCurrent("Globe Draw +4C rotation has not reached its physical store")
	}
	return g.drawLightRotation, nil
}

func (g *CurrentGlobe) BeginDrawLights(engineLight func() (CurrentEffectReference, error)) error {
	if err := g.physicalBytesAdmit(); err != nil {
		return err
	}
	g.byteF4 = 1
	light, err := g.currentDrawEngineLight(engineLight)
	if err != nil {
		return err
	}
	if err := g.physicalBytesAdmit(); err != nil {
		return err
	}
	g.drawLightRotation = light.node.local.Rotation
	g.drawLightRotationKnown = true
	return nil
}

func (g *CurrentGlobe) refreshDrawLight(ref CurrentEffectReference) error {
	tree, object, err := g.currentDrawEffect(ref)
	if err != nil {
		return err
	}
	return tree.RefreshLightScopes(object)
}

func (g *CurrentGlobe) UpdateDrawLights(camera CurrentCameraReference, engineLight func() (CurrentEffectReference, error)) error {
	light, err := g.BorrowDrawLight()
	if err != nil || light.IsNull() {
		return err
	}
	cameraTree, _, cameraNode, err := camera.live()
	if err != nil {
		return err
	}
	if cameraTree.effects != g.tree.effects {
		return unsupportedCurrent("Globe Draw Camera has a foreign process owner")
	}
	c := cameraNode.world.Rotation
	basis := [9]float32{c[2], c[1], -c[0], c[5], c[4], -c[3], c[8], c[7], -c[6]}
	engine, err := g.currentDrawEngineLight(engineLight)
	if err != nil {
		return err
	}
	saved, err := g.currentDrawSavedRotation()
	if err != nil {
		return err
	}
	engine.node.local.Rotation = currentTextureMatrixProduct(basis, saved)
	if err := (CurrentAVReference{node: engine.node}).Update(0, true); err != nil {
		return err
	}
	if err := g.refreshDrawLight(engine); err != nil {
		return err
	}

	for component := 0; component < 3; component++ {
		light, err = g.BorrowDrawLight()
		if err != nil {
			return err
		}

		srcTree, srcObject, e := g.currentDrawEffect(engine)
		if e != nil {
			return e
		}
		src, e := srcTree.currentLightForWrite(srcObject)
		if e != nil {
			return e
		}
		dstTree, dstObject, e := g.currentDrawEffect(light)
		if e != nil {
			return e
		}
		dst, e := dstTree.currentLightForWrite(dstObject)
		if e != nil {
			return e
		}
		switch component {
		case 0:
			copyCurrentLightColor(&dst.Value.Ambient, &src.Value.Ambient, &dst.Revision)
		case 1:
			copyCurrentLightColor(&dst.Value.Diffuse, &src.Value.Diffuse, &dst.Revision)
		case 2:
			copyCurrentLightColor(&dst.Value.Specular, &src.Value.Specular, &dst.Revision)
		}
	}

	light, err = g.BorrowDrawLight()
	if err != nil {
		return err
	}
	if _, _, err := g.currentDrawEffect(light); err != nil {
		return err
	}
	fixed := [9]float32{0, 0, 1, 0, 1, 0, -1, 0, 0}
	light.node.local.Rotation = currentTextureMatrixProduct(basis, fixed)

	light, err = g.BorrowDrawLight()
	if err != nil {
		return err
	}
	if _, _, err := g.currentDrawEffect(light); err != nil {
		return err
	}
	if err := (CurrentAVReference{node: light.node}).Update(0, true); err != nil {
		return err
	}
	light, err = g.BorrowDrawLight()
	if err != nil {
		return err
	}
	return g.refreshDrawLight(light)
}

func (g *CurrentGlobe) EndDrawLights(engineLight func() (CurrentEffectReference, error)) error {
	if err := g.physicalBytesAdmit(); err != nil {
		return err
	}
	light, err := g.currentDrawEngineLight(engineLight)
	if err != nil {
		return err
	}
	saved, err := g.currentDrawSavedRotation()
	if err != nil {
		return err
	}
	light.node.local.Rotation = saved
	if err := (CurrentAVReference{node: light.node}).Update(0, true); err != nil {
		return err
	}
	if err := g.refreshDrawLight(light); err != nil {
		return err
	}
	if err := g.physicalBytesAdmit(); err != nil {
		return err
	}
	g.byteF4 = 0
	return nil
}
