// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentGlobeLayerMapCall struct {
	property      *NIFTexturingPropertyRaw
	replacement   *currentTextureMapReplacement
	clearPending  bool
	running       bool
	updateStarted bool
	failure       error
}

func (g *CurrentGlobe) ApplyLayerMap(raw *NIFTextureDescriptorRaw) error {
	if err := g.layerMapOwnerLive(); err != nil {
		return err
	}
	land := g.land
	if land < 0 {
		g.pendingLayerMap = raw
		return nil
	}
	if err := g.layerMapCallBoundary(); err != nil {
		return err
	}
	return g.beginLayerMap(land, raw, false)
}

func (g *CurrentGlobe) ConsumePendingLayerMap() error {
	if err := g.layerMapOwnerLive(); err != nil {
		return err
	}
	if err := g.layerMapCallBoundary(); err != nil {
		return err
	}
	captured := g.pendingLayerMap
	if captured == nil {
		return nil
	}
	land := g.land
	if land < 0 {
		g.pendingLayerMap = nil
		return nil
	}
	return g.beginLayerMap(land, captured, true)
}

func (g *CurrentGlobe) FinishLayerMap() error {
	if err := g.layerMapOwnerLive(); err != nil {
		return err
	}
	call := g.layerMapCall
	if call == nil {
		return nil
	}
	if call.running {
		return unsupportedCurrent("Globe layer Map call is still executing its callback")
	}
	if call.updateStarted {
		return call.failure
	}
	if call.property == nil || call.replacement == nil {
		return unsupportedCurrent("Globe layer Map call lost its reached replacement")
	}
	call.running = true
	defer func() { call.running = false }()
	state, err := currentTexturingPropertyState(call.property)
	if err != nil {
		call.failure = err
		return err
	}
	if state.mapReplacement == call.replacement {
		if err = call.property.FinishCurrentTextureMapReplacement(); err != nil {
			call.failure = err
			return err
		}
	} else if state.mapReplacement != nil || !call.replacement.stored {
		err = unsupportedCurrent("Globe layer Map call lost its own replacement continuation")
		call.failure = err
		return err
	}

	call.replacement = nil
	return g.updateLayerMap(call)
}

func (g *CurrentGlobe) layerMapOwnerLive() error {
	if g == nil || g.tree == nil || g.assets == nil || g.fields == nil || g.retired || g.retirementAttempted {
		return unsupportedCurrent("Globe layer Map requires its live physical constructor")
	}
	if g.failure != nil {
		return errors.Join(unsupportedCurrent("Globe layer Map reached a stopped initialization"), g.failure)
	}
	return nil
}

func (g *CurrentGlobe) layerMapCallBoundary() error {
	if call := g.layerMapCall; call != nil {
		if call.running {
			return unsupportedCurrent("Globe layer Map call is still executing its callback")
		}
		if call.failure != nil {
			return call.failure
		}
		return unsupportedCurrent("Globe layer Map must finish its reached call first")
	}
	return nil
}

func (g *CurrentGlobe) layerMapLand(land int) (*plotCurrentAV, error) {
	if !g.tree.valid(land) {
		return nil, unsupportedCurrent("Globe layer Map lacks its reached land receiver")
	}
	node := g.tree.nodes[land]
	if g.landOwner.Borrow().node != node || node.effectSnapshot || node.effectLifetime == nil ||
		node.effectLifetime.terminal || node.effectLifetime.retired {
		return nil, unsupportedCurrent("Globe layer Map lost its physical A8 owning slot")
	}
	return node, nil
}

func (g *CurrentGlobe) beginLayerMap(land int, raw *NIFTextureDescriptorRaw, clearPending bool) error {
	node, err := g.layerMapLand(land)
	if err != nil {
		return err
	}

	ref, err := currentEntityAlphaLocalProperty(node, 8)
	if err != nil {
		return err
	}
	property, err := ref.Texturing()
	if err != nil {
		return err
	}
	if property == nil {

		return unsupportedCurrent("Globe layer Map lacks its actual Texturing receiver")
	}
	state, err := currentTexturingPropertyState(property)
	if err != nil {
		return err
	}
	if state.mapReplacement != nil {
		return unsupportedCurrent("Globe layer Map cannot adopt another pending replacement")
	}
	call := &currentGlobeLayerMapCall{property: property, clearPending: clearPending, running: true}
	g.layerMapCall = call
	defer func() { call.running = false }()
	if err = property.ReplaceCurrentTextureMap(7, raw); err != nil {
		call.failure = err
		call.replacement = state.mapReplacement
		if call.replacement == nil {

			g.layerMapCall = nil
		}
		return err
	}
	return g.updateLayerMap(call)
}

func (g *CurrentGlobe) updateLayerMap(call *currentGlobeLayerMapCall) error {

	land := g.land
	call.updateStarted = true
	if _, err := g.layerMapLand(land); err != nil {
		call.failure = err
		return err
	}
	if err := g.tree.UpdateAndParents(land, CurrentUpdate{Time: 0, Controllers: true, VisitHidden: true}); err != nil {
		call.failure = err
		return err
	}
	if call.clearPending {
		g.pendingLayerMap = nil
	}
	g.layerMapCall = nil
	return nil
}
