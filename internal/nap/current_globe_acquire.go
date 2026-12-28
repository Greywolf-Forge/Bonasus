// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) firstGlobeGeometry(root int) (int, error) {
	if s == nil || !s.valid(root) {
		return -1, errors.New("Globe geometry search has no physical root")
	}
	n := s.nodes[root]
	if n.shape != nil {
		return root, nil
	}
	if !s.IsNode(root) {
		return -1, nil
	}
	for i := 0; i < len(n.children); i++ {
		child := n.children[i]
		if child < 0 {
			continue
		}
		found, err := s.firstGlobeGeometry(child)
		if err != nil || found >= 0 {
			return found, err
		}
	}
	return -1, nil
}

func loadGlobeModel(assets *CurrentAssets, dst *CurrentTree, path string) (*CurrentAsset, error) {
	asset, err := assets.Acquire(path, 4)
	if err != nil {
		return nil, err
	}
	if asset == nil {
		return nil, errors.New("Globe model acquisition returned no physical output")
	}
	if asset.Origin == nil {
		return nil, abandonCurrentAssetSlots(errors.New("Globe model acquisition returned no physical SOURCE"), false, asset.root)
	}
	if _, err = dst.AdoptCurrent(asset.Origin); err != nil {
		return nil, abandonCurrentAssetSlots(err, false, asset.root)
	}
	return asset, nil
}

func (c *currentGlobeCap) acquireGeometry(assets *CurrentAssets, path string, grid *currentGlobeGrid, height globeHeight, dimensions globeDimensions, fields *GlobeProcessFields, wrapX, wrapY func() (bool, error)) (err error) {
	first, err := loadGlobeModel(assets, c.tree, path)
	if err != nil {
		return err
	}
	temporary := first
	defer func() {
		if temporary != nil {
			if releaseErr := temporary.ReleaseRoot(); releaseErr != nil {

				err = abandonCurrentAssetSlots(errors.Join(err, releaseErr), true, temporary.root)
			}
		}
	}()
	working, e := c.tree.firstGlobeGeometry(first.Origin.root)
	if e != nil {
		return e
	}
	if working < 0 {
		return errors.New("working globe geometry is missing")
	}
	geometryRef, e := c.tree.AVReference(working)
	if e != nil {
		return e
	}

	e = c.workingOwner.Set(geometryRef)
	if c.workingOwner.Borrow() == geometryRef {
		c.working = working
	}
	if e != nil {
		return e
	}
	second, e := loadGlobeModel(assets, c.tree, path)
	if e != nil {
		return e
	}

	temporary = nil
	if e = first.ReleaseRoot(); e != nil {

		return abandonCurrentAssetSlots(e, true, first.root, second.root)
	}
	temporary = second
	overlay, e := c.tree.firstGlobeGeometry(second.Origin.root)
	if e != nil {
		return e
	}
	if overlay < 0 {
		return errors.New("globe overlay geometry is missing")
	}
	geometryRef, e = c.tree.AVReference(overlay)
	if e != nil {
		return e
	}

	e = c.overlayOwner.Set(geometryRef)
	if c.overlayOwner.Borrow() == geometryRef {
		c.overlay = overlay
	}
	if e != nil {
		return e
	}

	if err = c.tree.RemoveFirstLocalProperty(c.overlay, "NiMaterialProperty"); err != nil {
		return err
	}
	if err = c.tree.PrepareUnitProperties(c.overlay); err != nil {
		return err
	}
	if err = c.tree.Update(c.working, CurrentUpdate{VisitHidden: true}); err != nil {
		return err
	}
	workingData, err := c.tree.GeometryData(c.working)
	if err != nil {
		return err
	}
	workingData.maskConsistency(0x0fff, 0x8000)
	overlayData, err := c.tree.GeometryData(c.overlay)
	if err != nil {
		return err
	}
	overlayData.maskConsistency(0x0fff, 0)
	if err = c.initialize(grid, height, dimensions, fields, wrapX, wrapY); err != nil {
		return err
	}
	local, err := c.tree.nodes[c.overlay].unitLocalProperties()
	if err != nil {
		return err
	}
	_, ref, err := local.first("NiTexturingProperty")
	if err != nil {
		return err
	}
	if !ref.present() {
		return errors.New("globe overlay has no local texture property")
	}
	property, err := ref.texturing()
	if err != nil {
		return err
	}
	if property == nil || len(property.Textures) == 0 || !property.Textures[0].Enabled {
		return errors.New("globe overlay has no base texture descriptor")
	}

	textureRef, err := property.Textures[0].CurrentSourceTexture()
	if err != nil {
		return err
	}
	return c.originalTexture.Set(textureRef)
}
