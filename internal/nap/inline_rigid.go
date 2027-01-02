// SPDX-License-Identifier: MIT

package nap

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

type InlineRig struct {
	sourceRecords []NIFRecordRange
	stateOnly     bool
	wholeScene    bool
	rig           *Rig
	channels      []inlineChannel
	raster        []InlineRaster
	materials     map[int32]*InlineMaterial
	textures      map[int32]*InlineTexture
}

type InlineRaster struct {
	Vertex  *VertexColorMode
	Depth   *NIFZBufferPropertyRaw
	Stencil *NIFStencilPropertyRaw
	Flat    bool
}

func EffectiveRaster(data []byte, h NIFContainerHeader, records []NIFRecordRange, p map[string]int32) (InlineRaster, error) {
	var st InlineRaster
	if id, ok := p["NiVertexColorProperty"]; ok {
		st.Vertex = records[id].VertexColor
	}
	if id, ok := p["NiZBufferProperty"]; ok {
		v, e := DecodeNIFPropertyRaw(data, h, records[id])
		if e != nil {
			return st, e
		}
		st.Depth = v.ZBuffer
	}
	if id, ok := p["NiStencilProperty"]; ok {
		v, e := DecodeNIFPropertyRaw(data, h, records[id])
		if e != nil {
			return st, e
		}
		st.Stencil = v.Stencil
	}
	return st, nil
}

func (p *InlinePlayback) Raster(i int) InlineRaster { return p.source.raster[i] }
func (p *InlinePlayback) ChannelCount() int         { return len(p.states) }

type inlineChannel struct {
	physicalController      *currentTimeController
	physicalPath            bool
	physicalTransformTarget bool
	visibility              bool
	boolInput               *currentBoolSource
	floatInput              *currentFloatSource
	pointInput              *currentPoint3Source
	lookAtInput             *currentLookAtSource
	morphInput              *KFGeomMorpherController
	controller              int32
	transform               *trackBinding
	path                    *currentTransformInterpolator
	transformInput          *currentTransformSource
	legacyLookAt            *currentLegacyLookAtSource
	occurrence              int
	node                    int
	property                int32
	texture                 *uvBinding
	color                   bool
	colorTarget             uint16
	clock                   KFController
	keys                    KFTrack
	posed                   [3]float32
	textureInput            *currentTextureSelector
	modifierActive          *currentModifierActiveSource
}

func PrepareInlineRig(data []byte, h NIFContainerHeader, walk NIFRecordWalk) (*InlineRig, error) {
	var shapes bool
	for _, r := range walk.Records {
		if r.Type == "NiTriShape" || r.Type == "NiTriStrips" {
			shapes = true
			break
		}
	}
	if !shapes {
		return nil, nil
	}
	geo, e := geometryFromWalk(data, h, walk, false)
	if e != nil {
		return nil, e
	}
	rig, e := geo.prepareRig(data)
	if e != nil {
		return nil, e
	}
	return prepareInlineChannels(rig, walk, false)
}

func prepareInlineChannels(rig *Rig, walk NIFRecordWalk, includeSkin bool) (*InlineRig, error) {
	src := &InlineRig{rig: rig}
	src.raster = make([]InlineRaster, len(rig.shapes))
	for i := range rig.shapes {
		src.raster[i] = rig.shapes[i].Raster
	}

	owners := map[int32]bool{}
	for shapeIndex, s := range rig.shapes {
		if !includeSkin && s.Bones != 0 {
			return nil, fmt.Errorf("inline rigid shape %d requires skin", s.Object)
		}
		if skin := rig.skins[shapeIndex]; skin != nil {
			for _, bone := range skin.instance.Bones {
				for i := int(bone); i >= 0; i = rig.graph[i].parent {
					owners[int32(i)] = true
				}
			}
		}
		if s.Material != nil {
			owners[s.materialID] = true
		}
		if s.Texturing != nil {
			owners[s.texturingID] = true
		}
		for i := int(s.Object); i >= 0; i = rig.graph[i].parent {
			owners[int32(i)] = true
		}
	}
	records := walk.Records
	legacy, err := currentInlineLegacyTransformLink(records)
	if err != nil {
		return nil, err
	}
	bound := map[int32]bool{}

	bind := func(owner int32, occurrence int) error {
		if !owners[owner] || bound[owner] {
			return nil
		}
		bound[owner] = true
		visited := map[int32]bool{}
		for id := recordLink(records[owner], "controller"); id >= 0; {
			if int(id) >= len(records) {
				return errors.New("inline controller outside the record table")
			}
			if visited[id] {
				return errors.New("cycle in inline controller chain")
			}
			visited[id] = true

			if passiveInlineTarget(&records[id], owner, &records[owner]) {
				id = currentControllerClock(&records[id]).Next
				continue
			}
			var ch inlineChannel
			var e error
			if isCurrentLegacyTransform(&records[id]) {
				ch, e = bindCurrentLegacyTransform(records, owner, id, legacy)
			} else {
				ch, e = bindInline(records, owner, id)
			}
			if e != nil {
				return e
			}
			ch.occurrence = occurrence
			src.channels = append(src.channels, ch)
			id = ch.clock.Next
		}
		return nil
	}
	if e := visitInlineOwners(walk, bind); e != nil {
		return nil, e
	}
	for id := range owners {
		if !bound[id] {
			return nil, fmt.Errorf("rigid owner %d outside the reached root", id)
		}
	}
	return src, nil
}
func passiveInlineTarget(record *NIFRecordRange, owner int32, target *NIFRecordRange) bool {

	switch record.Type {
	case "NiMultiTargetTransformController", "NiTransformController", "NiVisController":
		if target.Local == nil {
			return false
		}
	case "NiAlphaController", "NiMaterialColorController":
		if target.Type != "NiMaterialProperty" {
			return false
		}
	case "NiTextureTransformController":
		if target.Type != "NiTexturingProperty" || record.TextureMotion == nil {
			return false
		}
	default:
		return false
	}
	c := currentControllerClock(record)
	if c == nil || c.Target != owner || c.Interpolator != -1 || !currentNullController(record) ||
		!finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return false
	}
	if c.Flags&0x20 != 0 {
		return true
	}

	for _, link := range record.References {
		if record.Type == "NiMultiTargetTransformController" {
			if link.Role == "target" {
				return link.Value == owner
			}
		} else if link.Role == "interpolator" {
			return link.Value == -1
		}
	}
	return false
}

func bindInline(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	if isCurrentTextureController(&records[id]) {
		return bindCurrentTextureController(records, owner, id)
	}
	if isCurrentLegacyAlpha(&records[id]) {
		return bindCurrentLegacyAlpha(records, owner, id)
	}
	if isCurrentLegacyMaterialColor(&records[id]) {
		return bindCurrentLegacyMaterialColor(records, owner, id)
	}
	if records[id].Type == "NiGeomMorpherController" {
		return bindCurrentInlineMorph(records, owner, id)
	}
	if records[id].Type == "NiVisController" {
		return bindCurrentVisibility(records, owner, id)
	}
	ch := inlineChannel{controller: id, node: -1, property: -1}
	r := &records[id]
	c := r.Clock
	if m := r.TextureMotion; m != nil {
		c = &m.KFController
	}
	if c == nil || c.Target != owner || c.Interpolator < 0 || int(c.Interpolator) >= len(records) {
		return ch, fmt.Errorf("invalid inline controller %d %s on owner %d", id, r.Type, owner)
	}
	ch.clock = *c
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return ch, errors.New("nonfinite inline controller range")
	}
	it := &records[c.Interpolator]
	switch r.Type {
	case "NiTransformController":
		if it.Type == "NiPathInterpolator" && records[owner].Local != nil {
			path, err := bindInlinePath(records, c.Interpolator)
			ch.node, ch.path = int(owner), path
			return ch, err
		}
		if input := currentLookAtDescriptor(it); input != nil {
			if records[owner].Local == nil {
				return ch, errors.New("CURRENT LookAt owner lacks Local")
			}
			bound, err := bindCurrentLookAt(records, c.Interpolator)
			if err != nil {
				return ch, err
			}
			ch.node, ch.lookAtInput = int(owner), bound
			ch.clock.Flags |= 0x80
			return ch, nil
		}
		tr := it.TransformInterpolator
		if records[owner].Local == nil || tr == nil {
			return ch, errors.New("inline transform owner or interpolation missing")
		}
		ch.node = int(owner)
		ch.transform = &trackBinding{node: int(owner), pose: &tr.Pose}
		if tr.Data >= 0 {
			if int(tr.Data) >= len(records) {
				return ch, errors.New("inline transform data outside the record table")
			}
			ch.transform.curve = records[tr.Data].TransformData
			if ch.transform.curve == nil {
				return ch, errors.New("inline transform data missing")
			}
			if e := ch.transform.prepareCurve(); e != nil {
				return ch, e
			}
		}
	case "NiMaterialColorController":
		in := it.PointInterpolator
		if records[owner].Type != "NiMaterialProperty" || it.Type != "NiPoint3Interpolator" || in == nil {
			return ch, fmt.Errorf("unbound material colour selector %d or input on %d", r.ColorTarget, owner)
		}
		ch.property, ch.color, ch.colorTarget, ch.posed = owner, true, r.ColorTarget&7, in.Point
		point, err := bindCurrentPoint3(records, c.Interpolator)
		if err != nil {
			return ch, err
		}
		ch.pointInput = point
	case "NiTextureTransformController", "NiAlphaController":
		input, err := bindCurrentFloat(records, c.Interpolator)
		if err != nil {
			return ch, err
		}
		ch.floatInput = input
		ch.property = owner
		if m := r.TextureMotion; m != nil {
			if records[owner].Type != "NiTexturingProperty" || m.ShaderMap || m.Member > 4 {
				return ch, errors.New("unbound inline texture target")
			}
			ch.texture = &uvBinding{controller: id, property: owner, slot: int(m.Slot), member: int(m.Member)}
		} else if records[owner].Type != "NiMaterialProperty" {
			return ch, errors.New("inline alpha owner is not a material")
		}
	default:
		return ch, fmt.Errorf("unbound inline controller %s on %d", r.Type, owner)
	}
	if e := validateTrack(ch.keys); e != nil {
		return ch, e
	}
	return ch, nil
}

type InlinePlayback struct {
	source                     *InlineRig
	Pose                       *Pose
	states                     []inlineState
	managedStates              map[int32]*inlineState
	nodes                      map[int]PoseNode
	propertyErrors             map[int32]error
	materialRevisions          map[int32]uint32
	bools                      map[int32]*currentBoolState
	floats                     map[int32]*currentFloatState
	points                     map[int32]*currentPoint3State
	lookAts                    map[int32]*currentLookAtState
	transforms                 map[int32]*currentTransformState
	paths                      map[int32]*currentTransformInterpolator
	pathBank                   CurrentPathBankProcess
	legacyLookAts              map[int32]*currentLegacyLookAt
	morphs                     map[int32]*currentInlineMorph
	morphData                  map[int32]*currentMorphData
	textureControllers         map[int32]*currentTextureController
	namedModifiers             map[int32]*currentNamedModifier
	namedModifierPostLinkNext  int
	namedModifierPostLinkIssue error
}
type inlineState struct {
	first, last, accumulated, scaled float32
	key                              int
	forced                           bool
}

func (s *InlineRig) Instance() *InlinePlayback {
	return s.instanceWithTexturing(nil)
}

func (s *InlineRig) instanceWithTexturing(stream *currentSourceStream) *InlinePlayback {
	return s.bindInstance(stream, nil)
}

func (s *InlineRig) bindInstance(stream *currentSourceStream, pose *Pose) *InlinePlayback {
	p := &InlinePlayback{source: s, Pose: pose, states: make([]inlineState, len(s.channels)), nodes: make(map[int]PoseNode)}
	p.prepareCurrentBools()
	p.prepareCurrentModifierActives()
	p.prepareCurrentFloats()
	p.prepareCurrentPoints()
	p.prepareCurrentLookAts()
	p.prepareCurrentTransforms()
	p.prepareCurrentLegacyLookAts()
	p.initializeCurrentMorphs()
	if pose == nil {
		if s.rig != nil && !s.stateOnly {
			p.Pose = s.rig.Instance()
		} else {
			p.Pose = &Pose{materials: make(map[int32]*NIFMaterialPropertyRaw)}
		}
	}
	for id, source := range s.materials {
		if stream != nil {
			p.Pose.borrowPhysicalMaterial(id, stream.records[id].property.material)
		} else if p.Pose.materials[id] == nil {
			current := *source.initial
			p.Pose.materials[id] = &current
		}
	}
	for id, source := range s.textures {
		if stream != nil {
			p.Pose.borrowPhysicalTexture(id, stream.records[id].texturing)
		} else {
			p.Pose.ownTextureSource(id, source.initial)
		}
	}

	p.materialRevisions = make(map[int32]uint32, len(p.Pose.materials))
	for id, value := range p.Pose.materials {
		if value.current == nil {
			p.materialRevisions[id] = 1
		}
	}
	for i, c := range s.channels {
		p.states[i] = newInlineState(c.clock)
		if c.path != nil {
			if p.paths == nil {
				p.paths = make(map[int32]*currentTransformInterpolator)
			}

			input, path := *c.path, *c.path.path
			input.path = &path
			p.paths[c.clock.Interpolator] = &input
		}
		if c.texture != nil || c.textureInput != nil {
			p.Pose.ownTexture(c.property)
		}
	}

	p.prepareCurrentTextureControllers()
	return p
}

type InlineTimeCache struct {
	result, raw, start, stop float32
	cycle                    uint16
	live                     bool
}

func directChannel(tr KFTrack, t float32, dim int) float32 {
	keys := tr.Keys
	i := sort.Search(len(keys), func(i int) bool { return keys[i].Time >= t })
	if i == 0 {
		return keys[0].Value[dim]
	}
	if i == len(keys) {
		return keys[i-1].Value[dim]
	}
	a, b := &keys[i-1], &keys[i]
	return directMix(a, b, tr.Mode, (t-a.Time)/(b.Time-a.Time), dim)
}
func directMix(left, right *KFKey, mode uint32, fraction float32, i int) float32 {
	inv := float32(1 - fraction)
	av, bv := left.Value[i], right.Value[i]
	if mode == 1 {
		return float32(float32(inv*av) + float32(fraction*bv))
	}
	out, in := left.Out[i], right.In[i]
	delta := float32(bv - av)
	cubic := float32(float32(out+in) - float32(delta+delta))
	quadratic := float32(float32(delta*3) - float32(float32(out+out)+in))
	v := float32(float32(cubic*fraction) + quadratic)
	v = float32(float32(v*fraction) + out)
	return float32(float32(v*fraction) + av)
}

func (s *inlineState) sample(c *inlineChannel, t float32) ([3]float32, error) {
	a := c.posed
	keys := c.keys.Keys
	if len(keys) == 0 {
		return a, nil
	}
	if len(keys) == 1 {
		return [3]float32{keys[0].Value[0], keys[0].Value[1], keys[0].Value[2]}, nil
	}
	if t > keys[len(keys)-1].Time {
		return a, errors.New("inline sample past final key")
	}
	if t < keys[s.key].Time {
		s.key = 0
	}
	for t > keys[s.key+1].Time {
		s.key++
	}
	left, right := &keys[s.key], &keys[s.key+1]
	fraction := float32(float32(t-left.Time) / float32(right.Time-left.Time))
	count := 1
	if c.color {
		count = 3
	}
	for i := 0; i < count; i++ {
		a[i] = directMix(left, right, c.keys.Mode, fraction, i)
	}
	return a, nil
}

func (p *InlinePlayback) Sample(caller float32, cache *InlineTimeCache) error {
	_, err := p.SampleThrough(caller, cache, 0, math.MaxInt)
	return err
}

func (p *InlinePlayback) SampleThrough(caller float32, cache *InlineTimeCache, from, occurrence int) (int, error) {
	if from < 0 || from > len(p.states) || from < len(p.states) && cache == nil {
		return from, errors.New("invalid inline channel cursor or missing controller clock cache")
	}
	i := from
	for ; i < len(p.states) && p.source.channels[i].occurrence <= occurrence; i++ {
		if err := p.sampleChannel(i, caller, cache); err != nil {
			return i, err
		}
	}
	return i, nil
}

func (p *InlinePlayback) SampleOwner(owner int, caller float32, cache *InlineTimeCache) error {
	if owner < 0 {
		return errors.New("negative inline owner")
	}
	for i, c := range p.source.channels {
		if c.node != owner && int(c.property) != owner {
			continue
		}
		if cache == nil {
			return errors.New("missing inline controller clock cache")
		}
		if err := p.sampleChannel(i, caller, cache); err != nil {
			return err
		}
	}
	return nil
}
func (p *InlinePlayback) CurrentNode(owner int) (PoseNode, bool) {
	v, ok := p.nodes[owner]
	return v, ok
}

func (p *InlinePlayback) SampleNode(owner int, current PoseNode, caller float32, cache *InlineTimeCache) (PoseNode, error) {
	p.nodes[owner] = current
	if err := p.SampleOwner(owner, caller, cache); err != nil {
		return current, err
	}
	return p.nodes[owner], nil
}
func (p *InlinePlayback) sampleChannel(i int, caller float32, cache *InlineTimeCache) error {
	c := &p.source.channels[i]
	state := &p.states[i]
	if c.physicalController != nil {
		if c.physicalController.life.terminal {
			return unsupportedCurrent("CURRENT controller is terminal")
		}
		state = c.physicalController.state
	}
	if c.modifierActive != nil {
		return p.sampleCurrentModifierActive(c, state, caller, cache)
	}
	if c.legacyLookAt != nil {
		return unsupportedCurrent("legacy LookAt requires its physical CURRENT World context")
	}
	if c.physicalTransformTarget && c.transformInput != nil && c.transformInput.compact != nil {
		return unsupportedCurrent("physical compact Transform requires its CURRENT target context")
	}
	if c.transformInput != nil {
		return p.sampleCurrentTransform(i, caller, cache)
	}
	if c.morphInput != nil {
		return p.sampleCurrentMorphTime(c.controller, caller, cache)
	}
	if c.textureInput != nil {
		return p.sampleCurrentTexture(c, state, caller, cache)
	}
	if c.visibility && c.clock.Flags&0x20 != 0 {
		state.scaled = -math.MaxFloat32
		return nil
	}
	at, changed, e := state.time(c.clock, caller, cache)
	if e != nil {
		if p.recordPropertyError(c, e) {
			return nil
		}
		return e
	}
	if c.lookAtInput != nil {
		if p.source.wholeScene {
			return p.sampleSceneLookAt(c, at)
		}
		return unsupportedCurrent("LookAt requires its physical CURRENT context")
	}
	if !changed {
		return nil
	}
	if c.visibility {
		return p.sampleCurrentVisibility(c, at)
	}
	if c.path != nil {
		return p.sampleInlinePath(c, at)
	}
	if c.transform != nil {
		n, ok := p.nodes[c.node]
		if !ok {
			rec := &p.source.rig.geometry.Walk.Records[c.node]
			n = PoseNode{Local: *rec.Local, Hidden: rec.Flags&1 != 0}
		}
		if e := c.transform.applyTransform(&n, at, directChannel); e != nil {
			return e
		}
		p.nodes[c.node] = n
		return nil
	}
	var val [3]float32
	if c.pointInput != nil {
		var valid bool
		val, valid, e = p.sampleCurrentPoint3(c.pointInput, at)
		if e == nil && !valid {
			return nil
		}
	} else if c.floatInput != nil {
		var valid bool
		val[0], valid, e = p.sampleCurrentFloat(c.floatInput, at)
		if e == nil && !valid {
			return nil
		}
	} else {
		val, e = state.sample(c, at)
	}
	if e != nil {
		if p.recordPropertyError(c, e) {
			return nil
		}
		return e
	}
	if (p.source.materials[c.property] != nil || p.source.textures[c.property] != nil) && (!finite32(val[0]) || c.color && (!finite32(val[1]) || !finite32(val[2]))) {
		err := errors.New("nonfinite sampled property")
		if p.recordPropertyError(c, err) {
			return nil
		}
		return err
	}
	if val[0] == -math.MaxFloat32 && (!c.color || val[1] == -math.MaxFloat32 && val[2] == -math.MaxFloat32) {
		return nil
	}
	if c.texture != nil {
		if e = c.texture.apply(p.Pose, val[0]); e != nil {
			if p.recordPropertyError(c, e) {
				return nil
			}
			return e
		}
	} else if m := p.Pose.materials[c.property]; m != nil {
		if c.color {
			return p.writeCurrentMaterialColor(c.property, c.colorTarget, val)
		}
		return p.writeCurrentMaterialAlpha(c.property, val[0])
	}
	return nil
}

func (p *InlinePlayback) Apply() error { return p.Pose.Apply(p.nodes) }
