// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type currentUnitPropertyRef struct {
	origin                *CurrentImport
	record                int32
	generated             *currentGeneratedProperty
	texturingPointer      *NIFTexturingPropertyRaw
	propertyPointer       *currentPropertyLifetime
	observation           *currentUnitPropertyObservation
	controllerObservation *currentTimeController
	controllerObserved    bool
}

func (r currentUnitPropertyRef) physicalProperty() *currentPropertyLifetime {
	if r.propertyPointer != nil {
		return r.propertyPointer
	}
	if r.texturingPointer != nil {
		return r.texturingPointer.current
	}
	return nil
}

type currentGeneratedProperty struct {
	kind      string
	flags     uint16
	alpha     *NIFAlphaPropertyRaw
	material  *NIFMaterialPropertyRaw
	texturing *NIFTexturingPropertyRaw
	specular  *NIFSpecularPropertyRaw
	depth     *NIFZBufferPropertyRaw
	stencil   *NIFStencilPropertyRaw
	vertex    *VertexColorMode
}

func (r currentUnitPropertyRef) present() bool {
	return r.origin != nil || r.generated != nil || r.physicalProperty() != nil || r.observation != nil
}

type currentUnitProperties struct {
	shadowPending             *currentUnitShadowMaterial
	copyPending               *currentPropertyListCopy
	mutation                  *currentPropertyListMutation
	physical, linked, retired bool
	releaseIndex              int
	local                     []currentUnitPropertyRef
	surface                   *currentReachedProperties
	prepared                  bool
	fogObserved               bool
}

const (
	unitMaterial = iota
	unitTexturing
	unitAlpha
	unitSpecular
	unitDepth
	unitStencil
	unitVertex
	unitShade
	unitFog
	unitPropertyCount
)

type currentReachedProperties [unitPropertyCount]currentUnitPropertyRef

func (p *currentUnitProperties) reached(slot int) currentUnitPropertyRef {
	if p.surface == nil {
		return currentUnitPropertyRef{}
	}
	return p.surface[slot]
}

func (p *currentReachedProperties) share(known ...*currentReachedProperties) *currentReachedProperties {
	for _, old := range known {
		if old != nil && *old == *p {
			return old
		}
	}
	fresh := *p
	return &fresh
}

func (r currentUnitPropertyRef) kind() (string, error) {
	if r.generated != nil {
		return r.generated.kind, nil
	}
	if r.observation != nil {
		return r.observation.kind, nil
	}
	if p := r.physicalProperty(); p != nil {
		return p.kind, nil
	}
	if r.origin == nil {
		return "", nil
	}
	if r.origin.rig == nil || r.record < 0 || int(r.record) >= len(r.origin.rig.geometry.Walk.Records) {
		return "", errors.New("CURRENT Unit property has no physical source")
	}
	return r.origin.rig.geometry.Walk.Records[r.record].Type, nil
}

func (n *plotCurrentAV) unitLocalProperties() (*currentUnitProperties, error) {
	if n.unitProperties != nil {
		return n.unitProperties, nil
	}
	state := new(currentUnitProperties)
	if n.record == nil {
		return nil, errors.New("CURRENT Unit AV has no record")
	}
	for index := len(n.record.References) - 1; index >= 0; index-- {
		ref := n.record.References[index]
		if !strings.HasPrefix(ref.Role, "property[") || ref.Value == -1 {
			continue
		}
		if n.origin == nil || ref.Value < 0 {
			return nil, errors.New("CURRENT Unit has an invalid local property link")
		}
		link := currentUnitPropertyRef{origin: n.origin, record: ref.Value}
		if _, err := link.kind(); err != nil {
			return nil, err
		}
		state.local = append(state.local, link)
	}
	n.unitProperties = state
	return state, nil
}

func (s *currentUnitProperties) first(kind string) (int, currentUnitPropertyRef, error) {
	for index, ref := range s.local {
		actual, err := ref.kind()
		if err != nil {
			return -1, currentUnitPropertyRef{}, err
		}
		if actual == kind {
			return index, ref, nil
		}
	}
	return -1, currentUnitPropertyRef{}, nil
}

func (r currentUnitPropertyRef) alpha() (*NIFAlphaPropertyRaw, error) {
	if r.generated != nil {
		if r.generated.kind != "NiAlphaProperty" || r.generated.alpha == nil {
			return nil, errors.New("CURRENT generated alpha link has no actual payload")
		}
		return r.generated.alpha, nil
	}
	if r.observation != nil {
		return r.observation.alpha, nil
	}
	if p := r.physicalProperty(); p != nil {
		if p.alpha == nil || p.terminal {
			return nil, unsupportedCurrent("CURRENT Alpha link is not a live typed property")
		}
		return p.alpha, nil
	}
	if r.origin == nil {
		return nil, nil
	}
	kind, err := r.kind()
	if err != nil || kind != "NiAlphaProperty" {
		return nil, errors.New("CURRENT Unit alpha link names another property family")
	}
	i := r.origin
	if value := i.unitAlphas[r.record]; value != nil {
		return value, nil
	}

	decoded, err := DecodeNIFPropertyRaw(i.rig.sourceData, i.rig.geometry.Header, i.rig.geometry.Walk.Records[r.record])
	if err != nil {
		return nil, err
	}
	if decoded.Alpha == nil {
		return nil, errors.New("CURRENT Unit alpha source has no payload")
	}
	if i.unitAlphas == nil {
		i.unitAlphas = make(map[int32]*NIFAlphaPropertyRaw)
	}
	i.unitAlphas[r.record] = decoded.Alpha
	return decoded.Alpha, nil
}

func (r currentUnitPropertyRef) material() (*NIFMaterialPropertyRaw, error) {
	if r.generated != nil {
		if r.generated.kind != "NiMaterialProperty" || r.generated.material == nil {
			return nil, errors.New("generated Material has no physical payload")
		}
		return r.generated.material, nil
	}
	if r.observation != nil {
		return r.observation.material, nil
	}
	if p := r.physicalProperty(); p != nil {
		if p.material == nil || p.terminal {
			return nil, unsupportedCurrent("CURRENT Material link is not a live typed property")
		}
		return p.material, nil
	}
	if r.origin == nil {
		return nil, nil
	}
	kind, err := r.kind()
	if err != nil || kind != "NiMaterialProperty" || r.origin.controls == nil {
		return nil, errors.New("CURRENT Unit material has no existing physical bank")
	}
	return r.origin.controls.currentMaterialForWrite(r.record)
}

func (r currentUnitPropertyRef) texturing() (*NIFTexturingPropertyRaw, error) {
	if r.observation != nil {
		return r.observation.texturing, nil
	}
	if p := r.physicalProperty(); p != nil {
		if p.texturing == nil || p.terminal {
			return nil, unsupportedCurrent("CURRENT Texturing link is not a live typed property")
		}
		return p.texturing, nil
	}
	if r.texturingPointer != nil {
		if r.texturingPointer.current == nil || r.texturingPointer.current.terminal {
			return nil, unsupportedCurrent("CURRENT property state reached a retiring TexturingProperty")
		}
		return r.texturingPointer, nil
	}
	if r.generated != nil {
		if r.generated.kind != "NiTexturingProperty" || r.generated.texturing == nil {
			return nil, errors.New("generated Texturing has no physical payload")
		}
		return r.generated.texturing, nil
	}
	if r.origin == nil {
		return nil, nil
	}
	kind, err := r.kind()
	if err != nil || kind != "NiTexturingProperty" || r.origin.controls == nil || r.origin.controls.Pose == nil {
		return nil, errors.New("CURRENT Unit Texturing has no existing physical bank")
	}
	value := r.origin.controls.Pose.textures[r.record]
	if value == nil {
		return nil, errors.New("CURRENT Unit Texturing payload is absent")
	}
	return value, nil
}

func (s *CurrentTree) walkUnitAV(root int, visit func(int, *plotCurrentAV) error) error {
	if s == nil || !s.valid(root) {
		return errors.New("CURRENT Unit property traversal has no root")
	}
	active := make(map[int]bool)
	var walk func(int) error
	walk = func(id int) error {
		if !s.valid(id) || active[id] {
			return errors.New("CURRENT Unit property traversal has a broken child graph")
		}
		n := s.nodes[id]
		if err := visit(id, n); err != nil {
			return err
		}
		active[id] = true
		defer delete(active, id)
		for _, child := range n.children {
			if child >= 0 {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(root)
}

func (s *CurrentTree) walkUnitProperties(root int, visit func(int, *plotCurrentAV, *currentUnitProperties) error) error {
	return s.walkUnitAV(root, func(id int, n *plotCurrentAV) error {
		state, err := n.unitLocalProperties()
		if err != nil {
			return err
		}
		return visit(id, n, state)
	})
}

func (s *CurrentTree) PrepareLoadedUnitBody(root int, at float32) error {
	if err := s.PrepareUnitProperties(root); err != nil {
		return err
	}
	if err := s.RefreshLightScopes(root); err != nil {
		return err
	}
	return s.Update(root, CurrentUpdate{Time: at, VisitHidden: true, Controllers: true})
}

func (s *CurrentTree) PrepareUnitBoundAlpha(root int) error {
	return s.walkUnitProperties(root, func(_ int, _ *plotCurrentAV, state *currentUnitProperties) error {
		_, ref, err := state.first("NiAlphaProperty")
		if err != nil || !ref.present() {
			return err
		}
		value, err := ref.alpha()
		if err != nil {
			return err
		}
		if value.Flags&0x0200 == 0 {
			value.Threshold = 0
			value.Flags = value.Flags&0xf3ff | 0x1200
		}
		return nil
	})
}

func (s *CurrentTree) PrepareUnitShadowAlpha(root int) error {
	return s.walkUnitProperties(root, func(_ int, _ *plotCurrentAV, state *currentUnitProperties) error {
		_, ref, err := state.first("NiAlphaProperty")
		if err != nil || !ref.present() {
			return err
		}
		value, err := ref.alpha()
		if err != nil {
			return err
		}
		value.Flags &^= 0x2000
		return nil
	})
}

func (r currentUnitPropertyRef) hasUnitAlphaController() (bool, error) {
	if r.generated != nil {
		return false, nil
	}
	if r.origin != nil && r.origin.actor != nil {
		return false, unsupportedCurrent("Unit shadow predicate requires the reached pre-bind controller chain")
	}
	if p := r.physicalProperty(); p != nil {
		if p.terminal || (p.controller != nil && !p.controllerLinked) ||
			(p.baseLinked && p.controllerRef != -1 && !p.controllerLinked) {
			return false, unsupportedCurrent("Unit shadow predicate has no live physical controller head")
		}
		return currentControllerChainHasAlpha(p.controller)
	}
	if r.controllerObserved {
		return currentControllerChainHasAlpha(r.controllerObservation)
	}
	if r.origin == nil || r.origin.rig == nil {
		return false, nil
	}
	records := r.origin.rig.geometry.Walk.Records
	seen := make(map[int32]bool)
	for controller := recordLink(records[r.record], "controller"); controller != -1; {
		if controller < 0 || int(controller) >= len(records) || seen[controller] {
			return false, errors.New("CURRENT Unit material controller chain is invalid")
		}
		seen[controller] = true
		record := records[controller]
		kind := record.Type
		if kind == "NiKeyframeController" {
			kind = "NiTransformController"
		}
		if alpha, err := currentControllerIsKindOf(kind, "NiAlphaController"); alpha || err != nil {
			return alpha, err
		}
		controller = recordLink(record, "next")
	}
	return false, nil
}

func (s *CurrentTree) ShareUnitShadowMaterial(primary, shadow int) (bool, error) {
	if s != nil && s.shadowMaterialPending != nil {
		return false, unsupportedCurrent("Unit shadow material sharing must finish its exact pending outer call")
	}
	var selected currentUnitPropertyRef
	var selectedState *currentUnitProperties
	found := errors.New("unit material selected")
	err := s.walkUnitProperties(primary, func(_ int, _ *plotCurrentAV, state *currentUnitProperties) error {
		if state.mutation != nil || state.copyPending != nil || state.shadowPending != nil {
			return unsupportedCurrent("Unit shadow selection must finish the existing list call")
		}
		_, ref, err := state.first("NiMaterialProperty")
		if err != nil || !ref.present() {
			return err
		}
		match, err := ref.hasUnitAlphaController()
		if err != nil || !match {
			return err
		}
		if _, err := ref.material(); err != nil {
			return err
		}
		selected, selectedState = ref, state
		return found
	})
	if err != nil && err != found {
		return false, err
	}
	if selected.origin == nil {
		return false, nil
	}
	if selected.physicalProperty() != nil {
		return s.sharePhysicalUnitShadowMaterial(shadow, selected, selectedState)
	}
	err = s.walkUnitProperties(shadow, func(_ int, _ *plotCurrentAV, state *currentUnitProperties) error {
		index, _, err := state.first("NiMaterialProperty")
		if err != nil || index < 0 {
			return err
		}
		if state.physical {
			return unsupportedCurrent("physical Unit shadow sharing requires its actual physical selected material")
		}
		state.local = slices.Delete(state.local, index, index+1)
		state.local = slices.Insert(state.local, 0, selected)
		return nil
	})
	return true, err
}

func (s *CurrentTree) PrepareUnitProperties(root int) error {
	if s != nil && s.shadowMaterialPending != nil {
		return unsupportedCurrent("Properties visit must finish the pending Unit shadow material call")
	}
	if s != nil && s.effects != nil {
		return s.prepareCurrentProperties(root)
	}

	return s.walkUnitProperties(root, func(id int, n *plotCurrentAV, state *currentUnitProperties) error {
		if state.copyPending != nil {
			return unsupportedCurrent("Properties visit must finish its pending copy")
		}
		var inherited currentReachedProperties
		var above *currentReachedProperties
		if n.parent >= 0 {
			if !s.valid(n.parent) {
				return errors.New("CURRENT Unit property parent is absent")
			}
			parent := s.nodes[n.parent]
			if parent.unitProperties != nil && parent.unitProperties.prepared {
				if above = parent.unitProperties.surface; above != nil {
					inherited = *above
				}
			} else if parent.origin != nil {
				return unsupportedCurrent("Unit Properties AV %d has an unobserved parent property state", id)
			}
		}
		for _, ref := range state.local {
			kind, err := ref.kind()
			if err != nil {
				return err
			}
			switch kind {
			case "NiMaterialProperty":
				if _, err := ref.material(); err != nil {
					return err
				}
				inherited[unitMaterial] = ref
			case "NiTexturingProperty":
				if _, err := ref.texturing(); err != nil {
					return err
				}
				inherited[unitTexturing] = ref
			case "NiAlphaProperty":
				if _, err := ref.alpha(); err != nil {
					return err
				}
				inherited[unitAlpha] = ref
			case "NiSpecularProperty":
				inherited[unitSpecular] = ref
			case "NiZBufferProperty":
				inherited[unitDepth] = ref
			case "NiStencilProperty":
				inherited[unitStencil] = ref
			case "NiVertexColorProperty":
				inherited[unitVertex] = ref
			case "NiShadeProperty":
				inherited[unitShade] = ref
			}
		}
		state.surface, state.prepared = inherited.share(state.surface, above), true
		return nil
	})
}

func (s *CurrentTree) sampleUnitProperties(n *plotCurrentAV, at float32) error {
	for slot, ref := range n.unitProperties.local {
		if ref.generated != nil {
			continue
		}
		if ref.origin == nil {
			continue
		}
		if ref.origin.tree != s {
			return errors.New("CURRENT Unit property controller has a foreign tree")
		}

		physical, joined := ref.origin.runtime.(CurrentControllerRuntime)
		if joined {
			if err := ref.origin.sampleCurrentOwner(int(ref.record), -1, at, currentPropertyControllerVisit{node: n, slot: slot}); err != nil {
				return err
			}
			if err := physical.AfterCurrentProperty(int(ref.record)); err != nil {
				return err
			}
		} else if ref.origin.runtime != nil {
			if s.clock == nil {
				return errors.New("CURRENT property runtime lacks the shared clock cache")
			}
			if err := ref.origin.runtime.SampleOwner(int(ref.record), at, s.clock); err != nil {
				return err
			}
		} else if err := ref.origin.sampleCurrentOwner(int(ref.record), -1, at, currentPropertyControllerVisit{node: n, slot: slot}); err != nil {
			return err
		}
	}
	return nil
}

func (c *currentPose) projectUnitProperties(p *Pose) error {
	return projectCurrentDrawProperties(c.tree, p.Shapes, &c.unitTextureFiles)
}

func projectCurrentDrawProperties(tree *CurrentTree, shapes []RestShape, textureFiles *[][]string) error {
	for index := range shapes {
		shape := &shapes[index]
		node := tree.nodes[shape.Object]
		state := node.unitProperties
		shape.currentFog = currentFogPropertyBindingOf(node)
		if state == nil {
			continue
		}
		if !state.prepared {
			return unsupportedCurrent("Unit draw AV %d has no reached Properties visit", shape.Object)
		}
		for _, ref := range state.local {
			if ref.generated != nil && ref.generated.kind == "NiShadeProperty" && ref.generated.flags&1 == 0 {
				return unsupportedCurrent("generated NiShadeProperty flat shading requires its actual CURRENT draw lowering")
			}
		}
		var err error
		if err = projectCurrentRaster(shape, state); err != nil {
			return err
		}
		if shape.Raster.Flat && (shape.CurrentShader() != nil || shape.Shader != "" || node.particle() || node.legacyParticle()) {
			return unsupportedCurrent("flat shade requires a default triangle material")
		}
		if shape.Material, err = state.reached(unitMaterial).material(); err != nil {
			return err
		}
		shape.unitMaterial = state.reached(unitMaterial)
		if shape.Alpha, err = state.reached(unitAlpha).alpha(); err != nil {
			return err
		}
		shape.Alpha = shape.Alpha.deviceAlpha()
		ref := state.reached(unitTexturing)
		if shape.Texturing, err = ref.texturing(); err != nil {
			return err
		}
		if shape.Texturing == nil {
			shape.TextureFiles = nil
			continue
		}
		if len((*textureFiles)) != len(shapes) {
			(*textureFiles) = make([][]string, len(shapes))
		}
		if len((*textureFiles)[index]) != len(shape.Texturing.Textures) {
			(*textureFiles)[index] = make([]string, len(shape.Texturing.Textures))
		}
		shape.TextureFiles = (*textureFiles)[index]
		for slot, descriptor := range shape.Texturing.Textures {
			shape.TextureFiles[slot] = ""
			if !descriptor.Enabled {
				continue
			}
			if source, assigned := descriptor.CurrentUnitTexture(); assigned {
				if asset, ok := source.Asset(); ok {
					shape.TextureFiles[slot] = asset
				}
				continue
			}
			if descriptor.SourceTexture == -1 {
				continue
			}
			if ref.origin == nil || ref.origin.rig == nil {
				return unsupportedCurrent("CURRENT texture projection has no physical SourceTexture or record namespace")
			}
			records := ref.origin.rig.geometry.Walk.Records
			id := descriptor.SourceTexture
			if id < 0 || int(id) >= len(records) || records[id].Type != "NiSourceTexture" {
				return fmt.Errorf("CURRENT Unit texture slot %d has no actual source", slot)
			}
			shape.TextureFiles[slot] = records[id].ExternalTexture
		}
	}
	return nil
}

func (s *RestShape) CurrentUnitMaterial() (CurrentMaterialState, bool) {
	if s == nil {
		return CurrentMaterialState{}, false
	}
	if p := s.unitMaterial.physicalProperty(); p != nil {
		if p.material == nil || p.terminal || p.material.current != p {
			return CurrentMaterialState{}, false
		}
		value := *p.material
		value.current = nil
		return CurrentMaterialState{Value: value, Revision: p.materialRevision}, true
	}
	if p := s.unitMaterial.observation; p != nil && p.material != nil {
		value := *p.material
		value.current = nil
		return CurrentMaterialState{Value: value, Revision: p.materialRevision}, true
	}
	if s.unitMaterial.origin == nil {
		return CurrentMaterialState{}, false
	}
	return s.unitMaterial.origin.CurrentMaterial(s.unitMaterial.record)
}

func (p *currentUnitProperties) snapshot(origins map[*CurrentImport]*CurrentImport, generated map[*currentGeneratedProperty]*currentGeneratedProperty, memo *currentPropertyObservationMemo, animation *currentAnimationSnapshot) (*currentUnitProperties, error) {
	if p == nil {
		return nil, nil
	}
	out := *p
	out.physical = false
	out.mutation = nil
	out.copyPending = nil
	out.shadowPending = nil
	out.local = slices.Clone(p.local)
	rebase := func(ref *currentUnitPropertyRef) error {
		if ref.generated != nil {
			ref.texturingPointer, ref.propertyPointer, ref.observation = nil, nil, nil
			copy := generated[ref.generated]
			if copy == nil {
				value := *ref.generated
				if value.alpha != nil {
					alpha := *value.alpha
					alpha.current = nil
					value.alpha = &alpha
				}
				if value.material != nil {
					v := *value.material
					v.current = nil
					value.material = &v
				}
				value.texturing = cloneGeneratedTexturing(value.texturing)
				if value.specular != nil {
					v := *value.specular
					value.specular = &v
				}
				if value.depth != nil {
					v := *value.depth
					value.depth = &v
				}
				if value.stencil != nil {
					v := *value.stencil
					value.stencil = &v
				}
				if value.vertex != nil {
					v := *value.vertex
					value.vertex = &v
				}
				copy = &value
				generated[ref.generated] = copy
			}
			ref.generated = copy
			return nil
		}
		if physical := ref.physicalProperty(); physical != nil {
			if physical.terminal || (physical.controller != nil && !physical.controllerLinked) ||
				(physical.baseLinked && physical.controllerRef != -1 && !physical.controllerLinked) {
				return unsupportedCurrent("property snapshot has no live owning controller head")
			}
			ref.controllerObservation = animation.controller(physical.controller)
			ref.controllerObserved = true
		} else if ref.controllerObserved {
			ref.controllerObservation = animation.controller(ref.controllerObservation)
		}
		if ref.origin == nil || origins[ref.origin] == nil && ref.physicalProperty() != nil {
			value, err := memo.capture(*ref)
			if err != nil {
				return err
			}
			ref.origin, ref.observation = nil, value
			ref.texturingPointer, ref.propertyPointer = nil, nil
			return nil
		}
		var flags *currentUnitPropertyObservation
		kind := ""
		if p := ref.physicalProperty(); p != nil {
			kind = p.kind
		} else if ref.observation != nil {
			kind = ref.observation.kind
		}
		switch kind {
		case "NiZBufferProperty", "NiVertexColorProperty", "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiStencilProperty", "NiShadeProperty", "NiFogProperty":
			var err error
			flags, err = memo.capture(*ref)
			if err != nil {
				return err
			}
		}
		ref.texturingPointer, ref.propertyPointer, ref.observation = nil, nil, flags
		origin := origins[ref.origin]
		if origin == nil {
			return errors.New("CURRENT property snapshot lacks its full namespace closure")
		}
		ref.origin = origin
		return nil
	}
	for index := range out.local {
		if err := rebase(&out.local[index]); err != nil {
			return nil, err
		}
	}
	if p.surface != nil {

		shared := memo.reached[p.surface]
		if shared == nil {
			value := *p.surface
			for index := range value {
				if err := rebase(&value[index]); err != nil {
					return nil, err
				}
			}
			shared = &value
			if memo.reached == nil {
				memo.reached = make(map[*currentReachedProperties]*currentReachedProperties)
			}
			memo.reached[p.surface] = shared
		}
		out.surface = shared
	}
	return &out, nil
}

func (i *CurrentImport) cloneUnitAlphas(source *CurrentImport) {
	i.unitRasters = nil
	if source.unitRasters != nil {
		i.unitRasters = make(map[int32]*NIFPropertyRaw, len(source.unitRasters))
		for id, value := range source.unitRasters {
			i.unitRasters[id] = cloneCurrentRaster(value)
		}
	}
	i.unitAlphas = nil
	if source.unitAlphas == nil {
		return
	}
	i.unitAlphas = make(map[int32]*NIFAlphaPropertyRaw, len(source.unitAlphas))
	for id, value := range source.unitAlphas {
		copy := *value
		copy.current = nil
		i.unitAlphas[id] = &copy
	}
}
