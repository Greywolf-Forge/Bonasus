// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) PhysicalTriBasedSkinReference() (CurrentSkinReference, bool, error) {
	if err := r.live(); err != nil {
		return CurrentSkinReference{}, false, err
	}
	if r.node.record.Type != "NiTriShape" && r.node.record.Type != "NiTriStrips" {
		return CurrentSkinReference{}, false, nil
	}
	if r.node.geometry == nil {
		return CurrentSkinReference{}, true, unsupportedCurrent("TriBased Skin borrow requires its physical Geometry")
	}
	return CurrentSkinReference{r.node.geometry.skin}, true, nil
}
