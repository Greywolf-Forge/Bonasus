//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type unitTrail struct {
	sub                    *unitSubRuntime
	issuer                 *nap.EffectIssuer
	texture                nap.CurrentSourceTextureReference
	texturePath            string
	canonicalSun           nap.CurrentEffectProvenance
	node, shape            nap.CurrentAVSlot
	history                *unitTrailHistory
	presence, drawTemp     nap.CurrentAVSlot
	construction           *unitTrailConstruction
	retired                bool
	tracedTick, tracedDraw bool
}
type unitTrailConstruction struct {
	raw             nap.NIFTriShapeDataRaw
	geometry        int
	geometryCaller  bool
	nodeCaller      bool
	properties      [5]nap.CurrentPropertyReference
	propertyCallers [5]bool
}

type unitTrailStartOutput struct {
	source nap.CurrentSourceTextureReference
	path   string
}

func (q unitSubQueries) trailResolution() (float32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	return detailFloat(q.provider, "UNIT_TRAIL_RESOLUTION")
}

func (sub *unitSubRuntime) startTrail(call unitSubCall) error {

	if err := sub.retireTrail(); err != nil {
		return err
	}
	width, err := call.queries.trailWidth()
	if err != nil {
		return err
	}
	if !(width > 0) || sub.root < 0 {
		return nil
	}
	path, err := call.queries.trailTexture()
	if err != nil {
		return err
	}
	assets := call.queries.host.graphicsAssets
	if assets == nil {
		return errors.New("Unit trail lacks its actual asset factory")
	}
	output := &unitTrailStartOutput{path: path}
	sub.trailStartOutput = output
	output.source, err = assets.AcquireFileSourceTexture(path, nil, 1)
	if err != nil {
		return err
	}
	issuer, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return err
	}
	trail := &unitTrail{sub: sub, issuer: issuer, texture: output.source, texturePath: path}
	sub.drawSpecialBC = trail
	sub.trailStartOutput = nil
	taper, err := call.queries.trailTaper()
	if err != nil {
		return err
	}
	length, err := call.queries.trailLength()
	if err != nil {
		return err
	}
	width, err = call.queries.trailWidth()
	if err != nil {
		return err
	}
	return trail.build(width, length, taper, call.queries.trailResolution, func(tree *nap.CurrentTree, node int) error {
		return call.queries.host.attachUnitTrailSun(trail, tree, node)
	})
}

func (t *unitTrail) position() ([3]float32, error) {
	if t == nil || t.sub == nil || t.sub.owner == nil || t.sub.owner.tree == nil {
		return [3]float32{}, errors.New("Unit trail position lost its actual Sub")
	}
	if t.sub.root >= 0 {
		world, err := t.sub.owner.tree.World(t.sub.root)
		return world.Translation, err
	}
	return t.sub.local.Translation, nil
}

func (t *unitTrail) build(width, length, taper float32, resolution func() (float32, error), attachSun func(*nap.CurrentTree, int) error) error {
	if t == nil || t.sub == nil || t.issuer == nil || t.retired || t.construction != nil {
		return errors.New("Unit trail Build lacks its actual constructor owner")
	}
	if t.sub.root < 0 {
		return nil
	}
	t.history = nil
	if err := t.shape.Clear(); err != nil {
		return err
	}
	t.history = &unitTrailHistory{width: width, length: length, taper: taper, time: 0}
	if resolution == nil {
		return errors.New("Unit trail Build lacks its resolution getter")
	}
	currentResolution, err := resolution()
	if err != nil {
		return err
	}
	prefix := &unitTrailConstruction{geometry: -1}
	t.construction = prefix
	if err = t.history.initialize(currentResolution, t.position, func() (nap.NIFVec2, error) {
		return t.issuer.ConstructionProfile().TrailUV, nil
	}, &prefix.raw); err != nil {
		return err
	}
	tree := t.sub.owner.tree
	prefix.geometryCaller = true
	prefix.geometry, err = tree.NewGeometry(nap.RestShape{Coordinates: nap.ShapeModelLocal, Data: prefix.raw})
	if err != nil {
		return err
	}
	ref, err := tree.AVReference(prefix.geometry)
	if err != nil {
		return err
	}
	if err = t.shape.Set(ref); err != nil {
		return err
	}
	prefix.geometryCaller = false
	prefix.raw = nap.NIFTriShapeDataRaw{}
	for i, kind := range []string{"NiTexturingProperty", "NiVertexColorProperty", "NiAlphaProperty", "NiZBufferProperty", "NiMaterialProperty"} {
		prefix.properties[i], err = t.issuer.NewCurrentProperty(kind)
		if err != nil {
			return err
		}
		prefix.propertyCallers[i] = true
	}
	texturing, err := prefix.properties[0].Texturing()
	if err != nil {
		return err
	}
	base, err := texturing.EnsureCurrentBaseMap()
	if err != nil {
		return err
	}
	if err = base.SetCurrentSourceTexture(t.texture); err != nil {
		return err
	}
	if err = prefix.properties[1].MaskFlags(0xffd1, 0x11); err != nil {
		return err
	}
	if err = prefix.properties[2].MaskFlags(0xffff, 0x201); err != nil {
		return err
	}
	alpha, err := prefix.properties[2].Alpha()
	if err != nil {
		return err
	}
	alpha.Threshold = 0
	if err = prefix.properties[3].MaskFlags(0xfffd, 1); err != nil {
		return err
	}
	if err = prefix.properties[2].MaskFlags(0xf3ff, 0x1000); err != nil {
		return err
	}
	if err = prefix.properties[4].InitializeGeneratedTrailMaterial(); err != nil {
		return err
	}
	for i, property := range prefix.properties {
		if err = tree.AttachPropertyReference(prefix.geometry, property); err != nil {
			return err
		}
		prefix.propertyCallers[i] = false
	}
	node := tree.NewNodeWithCapacity("", 1)
	prefix.nodeCaller = true
	nodeRef, err := tree.AVReference(node)
	if err != nil {
		return err
	}
	if err = t.node.Set(nodeRef); err != nil {
		return err
	}
	prefix.nodeCaller = false
	if err = tree.Attach(node, prefix.geometry, false); err != nil {
		return err
	}
	if attachSun == nil {
		return errors.New("Unit trail Build lacks its actual Sun attachment")
	}
	if err = attachSun(tree, node); err != nil {
		return err
	}
	if err = tree.RefreshLightScopes(node); err != nil {
		return err
	}
	if err = tree.PrepareUnitProperties(node); err != nil {
		return err
	}
	if err = tree.RefreshLightScopes(node); err != nil {
		return err
	}

	t.construction = nil
	t.trace("build-complete")
	return nil
}

func (h *services) attachUnitTrailSun(trail *unitTrail, tree *nap.CurrentTree, node int) error {
	manager := h.graphicsLights
	if manager == nil {
		return errors.New("Unit trail Sun attachment lacks its constructed light owner")
	}
	if manager.failure != nil {
		return manager.failure
	}
	light := manager.sun
	if light.asset == nil || light.asset.Origin == nil {
		return errors.New("Unit trail Sun attachment lost its physical selected light")
	}
	ref, err := light.asset.Origin.Tree().EffectReference(light.object)
	if err != nil {
		return err
	}
	if err := tree.AttachEffectReference(node, ref); err != nil {
		return err
	}
	trail.canonicalSun = ref.Provenance()
	return nil
}

func (t *unitTrail) data() (*nap.CurrentGeometryData, error) {
	tree, object, err := t.shape.Borrow().Resolve()
	if err != nil {
		return nil, err
	}
	if t.sub == nil || t.sub.owner == nil || tree != t.sub.owner.tree {
		return nil, errors.New("Unit trail Data lookup reached a foreign physical namespace")
	}
	return tree.GeometryData(object)
}
func (t *unitTrail) tick(delta float32, call unitSubCall) (bool, error) {
	return t.tickWithInputs(delta, unitTrailTickInputs{
		resolution: call.queries.trailResolution, position: t.position,
		fadeStart: call.queries.trailFadeStart, scale: call.globalUnitScale, falloff: call.queries.trailFadeFalloff,
	})
}

func (t *unitTrail) tickWithInputs(delta float32, in unitTrailTickInputs) (bool, error) {
	if t == nil || t.retired || t.construction != nil {
		return false, errors.New("Unit trail TIME reached an incomplete owner")
	}
	alive, err := t.history.advance(delta, in, func(visit func([]nap.NIFVec3, []nap.NIFVec2, []nap.NIFVec4) error) error {
		data, err := t.data()
		if err != nil {
			return err
		}
		return data.WriteGeneratedTrailStreams(visit)
	})
	if err != nil {
		return false, err
	}

	data, err := t.data()
	if err != nil {
		return false, err
	}
	if err = data.MaskConsistency(0xffff, 0x0fff); err != nil {
		return false, err
	}
	if !t.tracedTick {
		t.trace("first-time-complete")
		t.tracedTick = true
	}
	return alive, nil
}

func (t *unitTrail) present() (bool, error) {
	if t == nil || t.retired || !t.presence.Borrow().IsNull() {
		return false, errors.New("Unit trail presence has an unfinished caller slot")
	}
	if err := t.presence.Set(t.shape.Borrow()); err != nil {
		return false, err
	}
	present := !t.presence.Borrow().IsNull()
	if err := t.presence.Clear(); err != nil {
		return false, err
	}
	return present, nil
}
func (t *unitTrail) draw(call unitSubCall, sub *unitSubRuntime, publish func(presentation.UnitCurrentMember, int32) error) error {
	if t == nil || t.sub != sub || t.retired || t.construction != nil || publish == nil {
		return errors.New("Unit trail Draw lacks its physical owner/publication")
	}
	present, err := t.present()
	if err != nil || !present {
		return err
	}
	current := sub.drawSpecialBC
	if current == nil || current.sub != sub || !current.drawTemp.Borrow().IsNull() {
		return errors.New("Unit trail Draw lost its fresh BC/caller")
	}
	if err = current.drawTemp.Set(current.shape.Borrow()); err != nil {
		return err
	}
	priority, err := sub.SpatialRenderPriority(call.queries.provider)
	if err != nil {
		return err
	}
	tree, object, err := current.drawTemp.Borrow().Resolve()
	if err != nil {
		return err
	}
	class := sub.SpatialRenderClass()
	key := entitySpatialDrawKey(class, priority)
	if call.drawCamera == nil {
		return errors.New("Unit trail Draw lost its reached retained camera")
	}
	packet, err := presentation.CapturePreparedUnitGeneratedTexturedRenderPacket(tree, object, object, *call.drawCamera)
	if err != nil {
		return err
	}
	view := presentation.UnitCurrentView{
		Generated: &presentation.UnitCurrentGeneratedView{Root: object, Object: object, Packet: packet, CanonicalSun: current.canonicalSun}, Source: sub.file,
	}
	sub.drawViews = append(sub.drawViews, view)
	member := sub.captureMemberFrom(len(sub.drawViews) - 1)
	member.RenderClass = int(class)
	if err = publish(member, key); err != nil {
		return err
	}
	if err = current.drawTemp.Clear(); err != nil {
		return err
	}
	if !current.tracedDraw {
		current.trace("first-draw-complete")
		current.tracedDraw = true
	}
	return nil
}

func (t *unitTrail) retire() error {
	if t == nil || t.retired {
		return nil
	}
	if !t.presence.Borrow().IsNull() || !t.drawTemp.Borrow().IsNull() {
		return &nap.UnsupportedCurrent{Operation: "Unit trail has unfinished actual draw caller slots; exception unwind is not qualified"}
	}
	if prefix := t.construction; prefix != nil {
		if prefix.raw.Vertices != nil || prefix.raw.UVSets != nil || prefix.raw.VertexColors != nil || prefix.raw.TriangleIndices != nil {
			return &nap.UnsupportedCurrent{Operation: "Unit trail has unfinished actual constructor array callers; exception unwind is not qualified"}
		}
		if prefix.geometryCaller || prefix.nodeCaller {
			return &nap.UnsupportedCurrent{Operation: "Unit trail has unfinished actual AV constructor caller; exception unwind is not qualified"}
		}
		for _, pending := range prefix.propertyCallers {
			if pending {
				return &nap.UnsupportedCurrent{Operation: "Unit trail has unfinished actual property constructor callers; exception unwind is not qualified"}
			}
		}
	}

	t.history = nil
	if err := t.shape.Clear(); err != nil {
		return err
	}
	if err := t.node.Clear(); err != nil {
		return err
	}
	t.construction = nil
	t.retired = true
	t.trace("retire-complete")
	return nil
}
func (sub *unitSubRuntime) retireTrail() error {
	if sub.trailStartOutput != nil {
		return &nap.UnsupportedCurrent{Operation: "Unit trail has an unfinished actual source-texture caller; exception unwind is not qualified"}
	}
	if sub.drawSpecialBC == nil {
		return nil
	}
	if sub.drawSpecialBC.sub != sub {
		return errors.New("Unit trail retirement reached a foreign Sub owner")
	}
	if err := sub.drawSpecialBC.retire(); err != nil {
		return err
	}
	sub.drawSpecialBC = nil
	return nil
}
