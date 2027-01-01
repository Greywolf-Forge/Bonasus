package nap

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/pc24"
	"errors"
	"fmt"
	"maps"
	"math"
	"sort"
)

func LoadRig(c *assets.Catalog, name string) (*Rig, AssetRef, error) {
	return loadRig(c, name, false)
}

func loadRig(c *assets.Catalog, name string, keepStrips bool) (*Rig, AssetRef, error) {
	data, src, e := sourceBytes(c, name)
	if e != nil {
		return nil, src, e
	}
	geo, e := decodeGeometry(data, keepStrips)
	if e != nil {
		return nil, src, fmt.Errorf("%s: %w", name, e)
	}
	rig, e := geo.prepareRig(data)
	if e != nil {
		return nil, src, fmt.Errorf("%s: %w", name, e)
	}
	rig.sourcePath = name
	return rig, src, nil
}

type trackBinding struct {
	controllerKind, controllerID, propertyKind string
	sourceInput                                currentKFInputIdentity
	physicalInput                              currentSequenceReference
	sourceController                           int32
	staticQuaternion                           bool
	point                                      *KFInterpolator
	boolSource                                 *currentBoolSource
	lookAt                                     *KFLookAtInterpolator
	morphName                                  *currentMorphTargetName
	targetName                                 string
	color                                      *materialColor
	uv                                         *uvBinding
	node                                       int
	spline                                     *splineTrack
	compact                                    *KFCompact
	material                                   int32
	scalar                                     *scalarTrack
	curve                                      *KFCurve
	pose                                       *KFTransform
	hide                                       *bool
	visibilityKeys                             *KFTrack
}
type Clip struct {
	master   int
	rig      *Rig
	source   *KFFile
	sequence *KFSequence

	currentInputs bool

	blockNames [][5]string
	bindings   []trackBinding
	emitters   []emitterTrack
	hasMorph   bool
}
type extraFloatKey struct {
	node int
	name string
}
type Playback struct {
	extraFloats map[extraFloatKey]float32
	Emitters    []EmitterSample
	visibility  map[int]bool
	clip        *Clip
	Mesh        *Pose
	nodes       map[int]PoseNode
}

func (r *Rig) Bind(f *KFFile, s *KFSequence) (*Clip, error) {
	if s == nil {
		return nil, errors.New("nil KF sequence")
	}
	return r.BindAt(s.RootName, f, s)
}
func (r *Rig) BindAt(master string, f *KFFile, s *KFSequence) (*Clip, error) {
	return r.bindAt(master, f, s, false)
}

func (r *Rig) BindCurrent(f *KFFile, s *KFSequence) (*Clip, error) {
	if s == nil {
		return nil, errors.New("nil KF sequence")
	}
	return r.BindCurrentAt(s.RootName, f, s)
}

func (r *Rig) BindCurrentAt(master string, f *KFFile, s *KFSequence) (*Clip, error) {
	return r.bindAt(master, f, s, true)
}

func (r *Rig) bindAt(master string, f *KFFile, s *KFSequence, currentInputs bool) (*Clip, error) {
	if f == nil {
		return nil, errors.New("nil KF file")
	}
	if f.legacyNamedSequence() {
		timing, err := f.SequenceTiming(s)
		if err != nil {
			return nil, err
		}
		effective := *s
		effective.Weight, effective.Frequency = timing.Weight, timing.Frequency
		effective.Start, effective.Stop, effective.Cycle = timing.Start, timing.Stop, timing.Cycle
		s = &effective
	}
	if s == nil || !finite32(s.Start) || !finite32(s.Stop) || s.Stop < s.Start || !finite32(s.Frequency) || s.Frequency <= 0 || s.Cycle > 2 {
		return nil, errors.New("unsupported or invalid KF interval")
	}
	if s.Phase != 0 || s.PlayBackwards {
		return nil, unsupportedCurrent("KF sequence requires its phase/backwards clock operator")
	}
	palette, e := r.palette(master)
	if e != nil {
		return nil, e
	}
	clip := &Clip{rig: r, source: f, sequence: s, master: palette[master], currentInputs: currentInputs}
	if f.legacyNamedSequence() {
		if err := clip.bindLegacyNamed(f, s, palette); err != nil {
			return nil, err
		}
		return clip, nil
	}
	for _, block := range s.Blocks {
		names, e := f.runtimeBlockNames(block)
		if e != nil {
			return nil, e
		}
		clip.blockNames = append(clip.blockNames, names)
		clip.hasMorph = clip.hasMorph || names[2] == "NiGeomMorpherController"
		node, found := palette[names[0]]

		if !found {

			if block.Interpolator < 0 || int(block.Interpolator) >= len(f.Records) ||
				names[2] != "NiTransformController" || f.Records[block.Interpolator].Type != "NiLookAtInterpolator" || f.Records[block.Interpolator].LookAt == nil {
				continue
			}
			node = -1
		}
		textureControl := names[1] == "NiTexturingProperty" && names[2] == "NiTextureTransformController"
		colorControl := names[1] == "NiMaterialProperty" && names[2] == "NiMaterialColorController"
		lightColorControl := names[1] == "" && names[2] == "NiLightColorController"
		lightDimmerControl := names[1] == "" && names[2] == "NiLightDimmerController"
		floatExtraControl := names[1] == "" && names[2] == "NiFloatExtraDataController"
		emitterControl := names[1] == "" && names[2] == "NiPSysEmitterCtlr"
		morphControl := names[1] == "" && names[2] == "NiGeomMorpherController"
		if !emitterControl && ((!colorControl && !textureControl && !lightColorControl && !floatExtraControl && names[3] != "") || (!morphControl && names[4] != "")) {
			return nil, fmt.Errorf("unresolved KF model binding %q", names)
		}
		if block.Interpolator < 0 || int(block.Interpolator) >= len(f.Records) {
			return nil, errors.New("missing KF interpolator")
		}
		source := f.Records[block.Interpolator]
		if emitterControl {
			if err := clip.bindEmitter(node, names[3], names[4], source, f); err != nil {
				return nil, fmt.Errorf("KF binding %q: %w", names, err)
			}
			continue
		}
		b := trackBinding{node: node, material: -1, controllerKind: names[2], controllerID: names[3], propertyKind: names[1], sourceInput: currentKFInputIdentity{file: f, record: block.Interpolator}, sourceController: block.Controller}
		it := source.Interpolator
		switch {
		case morphControl && source.Type == "NiFloatInterpolator" && it != nil:

			b.scalar = &scalarTrack{source: it}
			name := currentMorphTargetName{value: names[4], present: names[4] != ""}
			if f.VersionCode == 0 || f.VersionCode >= 0x0a020000 {
				name.present = block.Offsets[4] != 0xffff && block.Offsets[4] != 0xffffffff
			}
			b.morphName = &name
		case lightColorControl && source.Type == "NiPoint3Interpolator" && it != nil:
			b.point = it
		case floatExtraControl && it != nil && (source.Type == "NiFloatInterpolator" || (source.Type == "NiBSplineCompFloatInterpolator" && it.Spline != nil)):
			b.scalar, e = bindScalarInputs(it, f, currentInputs)
			if e != nil {
				return nil, e
			}
		case lightDimmerControl && (source.Type == "NiFloatInterpolator" || source.Type == "NiBSplineCompFloatInterpolator") && it != nil:
			b.scalar, e = bindScalarInputs(it, f, currentInputs)
			if e != nil {
				return nil, e
			}
		case colorControl && (source.Type == "NiPoint3Interpolator" || source.Type == "NiBSplineCompPoint3Interpolator") && it != nil:
			b.material = r.localProperty(node, names[1])
			b.color, e = bindMaterialColorInputs(names[3], it, f, currentInputs)
			if e != nil {
				return nil, e
			}
		case names[2] == "NiVisController" && (source.Type == "NiBoolInterpolator" || source.Type == "NiBoolTimelineInterpolator") && it != nil:
			b.hide, b.visibilityKeys, e = bindBool(it, f)
			if e != nil {
				return nil, e
			}
			var keys *KFTrack
			if it.Data >= 0 {
				keys = f.Records[it.Data].Track
			}
			b.boolSource, e = prepareCurrentBoolSource(block.Interpolator, it.Scalar, keys, source.Type == "NiBoolTimelineInterpolator")
			if e != nil {
				return nil, e
			}
		case (textureControl || names[2] == "NiAlphaController") && (source.Type == "NiFloatInterpolator" || source.Type == "NiBSplineCompFloatInterpolator") && it != nil:
			if textureControl && !currentInputs {

				b.uv, e = r.textureBinding(node, b.controllerID)
				if e != nil {
					return nil, e
				}
			} else if !textureControl {

				b.material = r.localProperty(node, names[1])
			}
			b.scalar, e = bindScalarInputs(it, f, currentInputs)
			if e != nil {
				return nil, e
			}
		case names[2] == "NiTransformController" && source.Type == "NiLookAtInterpolator" && source.LookAt != nil:
			b.lookAt, b.targetName = source.LookAt, names[0]
		case names[2] == "NiTransformController" && source.Compact != nil:
			b.pose, b.compact = &source.Compact.Pose, source.Compact
			if !currentInputs {
				b.spline, e = prepareSpline(source.Compact, f.Records)
				if e != nil {
					return nil, e
				}
			}
		case names[2] == "NiTransformController" && source.Type == "NiBoolInterpolator" && it != nil:

		case names[2] == "NiTransformController" && source.Type == "NiTransformInterpolator" && it != nil:
			b.pose = &it.Pose
			if it.Data >= 0 {
				if int(it.Data) >= len(f.Records) {
					return nil, errors.New("missing KF transform")
				}
				b.curve = f.Records[it.Data].Transform
				if b.curve == nil {
					return nil, errors.New("binding does not select transform data")
				}
				if !currentInputs {
					if e = b.prepareCurve(); e != nil {
						return nil, e
					}
				}
			}
		default:
			return nil, fmt.Errorf("unsupported KF binding %s on %s for %s", source.Type, names[2], names[0])
		}
		if why := transformValidityIssue(b.pose); why != "" {
			return nil, unsupportedCurrent("KF binding %q: %s", names, why)
		}
		clip.bindings = append(clip.bindings, b)
	}
	for _, track := range clip.emitters {
		if track.rate == nil || (track.inactive == nil && track.activeKeys == nil) {
			return nil, fmt.Errorf("emitter %d lacks its paired BirthRate or EmitterActive", track.modifier)
		}
	}
	return clip, nil
}
func (b *trackBinding) prepareCurve() error {
	var e error
	curve := *b.curve
	curve.Translation = tcbChannel(curve.Translation)
	curve.Scale = tcbChannel(curve.Scale)
	for i := range curve.Euler {
		curve.Euler[i] = tcbChannel(curve.Euler[i])
	}
	quaternion := curve.Rotation.Mode >= 1 && curve.Rotation.Mode <= 3
	if quaternion {
		curve.Rotation, e = prepareQuat(curve.Rotation)
		if e != nil {
			return e
		}
	} else if curve.Rotation.Mode != 0 && curve.Rotation.Mode != 4 {
		return fmt.Errorf("KF quaternion interpolation %d", curve.Rotation.Mode)
	}
	for _, t := range []KFTrack{curve.Translation, curve.Scale, curve.Euler[0], curve.Euler[1], curve.Euler[2]} {
		if e = validateTrack(t); e != nil {
			return e
		}
	}
	b.curve = &curve
	b.staticQuaternion = quaternion && len(curve.Rotation.Keys) != 0
	return nil
}

func (b *trackBinding) sampleRawTransform(t float32, value func(KFTrack, float32, int) float32) (KFTransform, bool, error) {
	out := currentBlendInvalidTransform()
	if boolInput, err := currentBoolTransformReceiver(b); boolInput || err != nil {
		return out, false, err
	}
	if b.lookAt != nil {
		return out, false, unsupportedCurrent("named LookAt requires its actual CURRENT owner, parent World and target World")
	}
	if b.compact != nil && b.spline == nil {
		return out, false, unsupportedCurrent("raw compact Transform requires its physical retained CURRENT input")
	}
	if base := b.pose; base != nil {
		if why := transformValidityIssue(base); why != "" {
			return out, false, unsupportedCurrent("KF transform: %s", why)
		}
		out = *base
		if b.spline != nil {
			out = b.spline.sample(t, out)
		}
	}
	if c := b.curve; c != nil {
		if len(c.Translation.Keys) > 0 {
			out.Translation = [3]float32{value(c.Translation, t, 0), value(c.Translation, t, 1), value(c.Translation, t, 2)}
		}
		if len(c.Scale.Keys) > 0 {
			out.Scale = value(c.Scale, t, 0)
		}
		if b.staticQuaternion {
			out.Rotation = quatAt(c.Rotation, t)
		}
		if c.Rotation.Mode == 4 {
			var axes [3]float32
			for i, tr := range c.Euler {
				if len(tr.Keys) > 0 {
					axes[i] = value(tr, t, 0)
				}
			}
			out.Rotation = xyzRotation(axes[0], axes[1], axes[2])
		}
	}
	return out, out.Translation[0] != currentBlendUnset || out.Rotation[1] != currentBlendUnset || out.Scale != currentBlendUnset, nil
}

func applyRawTransform(n *PoseNode, value KFTransform) error {
	if value.Translation[0] != currentBlendUnset {
		n.Local.Translation = NIFVec3{value.Translation[0], value.Translation[1], value.Translation[2]}
	}
	if value.Scale != currentBlendUnset {
		n.Local.Scale = math.Float32frombits(math.Float32bits(value.Scale) & 0x7fffffff)
	}
	if value.Rotation[1] != currentBlendUnset {
		for _, v := range value.Rotation {
			if !finite32(v) {
				return errors.New("nonfinite KF rotation")
			}
		}
		rot := matrix24(value.Rotation)
		for _, v := range rot {
			if !finite32(v) {
				return errors.New("nonfinite KF rotation matrix")
			}
		}
		n.Local.Rotation = rot
	}
	return nil
}

func (b *trackBinding) applyTransform(n *PoseNode, t float32, value func(KFTrack, float32, int) float32) error {
	raw, _, err := b.sampleRawTransform(t, value)
	if err != nil {
		return err
	}
	return applyRawTransform(n, raw)
}

func transformValidityIssue(pose *KFTransform) string {
	if pose != nil && pose.Valid != nil {
		for _, valid := range pose.Valid {
			if !valid {
				return "legacy transform validity mask requires its typed sampler"
			}
		}
	}
	return ""
}

func finite32(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
func validateTrack(t KFTrack) error {
	if err := validateTrackMode(t); err != nil {
		return err
	}
	return validateTrackKeys(t)
}
func validateTrackMode(t KFTrack) error {
	if len(t.Keys) > 0 && t.Mode != 1 && t.Mode != 2 && t.Mode != 3 {
		return fmt.Errorf("unsupported KF scalar/vector interpolation %d", t.Mode)
	}
	return nil
}

func validateTrackKeys(t KFTrack) error {
	for i, k := range t.Keys {
		if !finite32(k.Time) || i > 0 && k.Time <= t.Keys[i-1].Time {
			return errors.New("non-increasing or nonfinite KF time")
		}
		for j := range 4 {
			if !finite32(k.Value[j]) || !finite32(k.In[j]) || !finite32(k.Out[j]) {
				return errors.New("nonfinite KF key")
			}
		}
	}
	return nil
}
func channel(t KFTrack, time float32, dim int) float32 {
	i := sort.Search(len(t.Keys), func(i int) bool { return t.Keys[i].Time >= time })
	if i == 0 {
		return t.Keys[0].Value[dim]
	}
	if i == len(t.Keys) {
		return t.Keys[i-1].Value[dim]
	}
	a, b := &t.Keys[i-1], &t.Keys[i]
	u := float64(float32((time - a.Time) / (b.Time - a.Time)))
	av, bv := float64(a.Value[dim]), float64(b.Value[dim])
	if t.Mode == 1 {
		return float32((1-u)*av + u*bv)
	}
	delta := bv - av
	out, in := float64(a.Out[dim]), float64(b.In[dim])
	return float32((((out+in-2*delta)*u+(3*delta-2*out-in))*u+out)*u + av)
}
func xyzRotation(x, y, z float32) [4]float32 {

	sincos := func(angle float32) (float64, float64) {
		half := float32(pc24.Mul(float64(angle), .5))
		s, c := math.Sincos(float64(half))
		return float64(float32(s)), float64(float32(c))
	}
	sx, cx := sincos(x)
	sy, cy := sincos(y)
	sz, cz := sincos(z)
	mul, add, sub := pc24.Mul, pc24.Add, pc24.Sub
	a, b, c, d := mul(sz, sy), mul(cz, cy), mul(sz, cy), mul(cz, sy)
	return [4]float32{float32(add(mul(cx, b), mul(a, sx))), float32(sub(mul(b, sx), mul(a, cx))), float32(add(mul(cx, d), mul(c, sx))), float32(sub(mul(c, cx), mul(d, sx)))}
}
func quatMatrix(q [4]float32) (NIFMatrix3Raw, error) {
	w, x, y, z := q[0], q[1], q[2], q[3]
	norm := w*w + x*x + y*y + z*z
	if norm <= 0 || !finite32(norm) {
		return NIFMatrix3Raw{}, errors.New("invalid KF rotation")
	}
	k := 2 / norm
	return NIFMatrix3Raw{1 - k*(y*y+z*z), k * (x*y - z*w), k * (x*z + y*w), k * (x*y + z*w), 1 - k*(x*x+z*z), k * (y*z - x*w), k * (x*z - y*w), k * (y*z + x*w), 1 - k*(x*x+y*y)}, nil
}

func (c *Clip) Duration() float64 {
	return (float64(c.sequence.Stop) - float64(c.sequence.Start)) / float64(c.sequence.Frequency)
}
func (c *Clip) Instance() *Playback {
	return c.playOn(c.rig.Instance())
}

func (c *Clip) OnPose(mesh *Pose) (*Playback, error) {
	if mesh == nil || mesh.animationRig() != c.rig {
		return nil, errors.New("animation and actor use different rigs")
	}
	return c.playOn(mesh), nil
}
func (c *Clip) playOn(mesh *Pose) *Playback {
	for _, b := range c.bindings {
		if b.uv != nil {
			mesh.ownTexture(b.uv.property)
		}
	}
	p := &Playback{clip: c, Mesh: mesh, nodes: make(map[int]PoseNode, len(c.bindings))}
	if len(c.emitters) != 0 {
		p.Emitters = make([]EmitterSample, len(c.emitters))
	}
	return p
}

func (p *Playback) MixVisibility(layer *Clip) error {
	if layer == nil {
		p.visibility = nil
		return nil
	}
	if len(layer.emitters) != 0 || layer.rig != p.clip.rig || p.clip.sequence.Weight != 1 || layer.sequence.Weight != 1 {
		return errors.New("incompatible visibility mixer sources")
	}
	inputs := make(map[int]bool)
	for _, b := range layer.bindings {
		if b.hide == nil || b.pose != nil {
			return errors.New("additional action includes non-posed visibility channels")
		}
		if _, ok := inputs[b.node]; ok {
			return errors.New("repeated additional visibility controller")
		}
		inputs[b.node] = !*b.hide
	}
	for _, b := range p.clip.bindings {
		if v, ok := inputs[b.node]; ok && b.hide != nil {
			inputs[b.node] = v || !*b.hide
		}
	}
	p.visibility = inputs
	return nil
}
func (s *KFSequence) localTime(seconds float64) (float32, error) {
	if seconds < 0 || math.IsInf(seconds, 0) || math.IsNaN(seconds) {
		return 0, errors.New("invalid presentation clock")
	}
	span := float64(s.Stop) - float64(s.Start)
	elapsed := seconds * float64(s.Frequency)
	if span == 0 {
		elapsed = 0
	} else if elapsed > span {
		switch s.Cycle {
		case 0:
			elapsed = math.Mod(elapsed, span)
		case 1:
			elapsed = math.Mod(elapsed, 2*span)
			if elapsed > span {
				elapsed = 2*span - elapsed
			}
		case 2:
			elapsed = span
		}
	}
	return s.Start + float32(elapsed), nil
}
func (p *Playback) At(seconds float64) error {
	return p.at(seconds, nil)
}

func (p *Playback) at(seconds float64, locals map[int]PoseNode) error {
	if err := p.sampleNodes(seconds, locals); err != nil {
		return err
	}
	return p.Mesh.Apply(p.nodes)
}

func (b *trackBinding) validatePlayback(mesh *Pose) error {
	if b.morphName != nil {
		return unsupportedCurrent("Morph requires its retained CURRENT controller and deferred geometry draw")
	}
	if b.controllerKind == "NiLightDimmerController" || b.controllerKind == "NiLightColorController" {
		return unsupportedCurrent("managed light requires its physical CURRENT bank")
	}
	if b.controllerKind == "NiTextureTransformController" && b.uv == nil {
		return unsupportedCurrent("Texture requires its retained CURRENT controller, loaded selector and descriptor cache")
	}
	if b.lookAt != nil {
		return unsupportedCurrent("named LookAt requires retained CURRENT execution")
	}
	if b.controllerKind == "NiAlphaController" && (b.material < 0 || mesh.rig.geometry.Walk.Records[b.material].Type != "NiMaterialProperty") {
		return unsupportedCurrent("Alpha property fallback requires retained CURRENT owner binding")
	}
	if b.controllerKind == "NiMaterialColorController" && (b.material < 0 || mesh.rig.geometry.Walk.Records[b.material].Type != "NiMaterialProperty") {
		return unsupportedCurrent("MaterialColor property fallback requires retained CURRENT owner binding")
	}
	return nil
}

func (p *Playback) applyScalar(b *trackBinding, val float32) error {
	if b.controllerKind == "NiFloatExtraDataController" {
		if p.extraFloats == nil {
			p.extraFloats = make(map[extraFloatKey]float32)
		}
		p.extraFloats[extraFloatKey{b.node, b.controllerID}] = val
	} else if b.uv != nil {
		if e := b.uv.apply(p.Mesh, val); e != nil {
			return e
		}
	} else if prop := p.Mesh.materials[b.material]; prop != nil {
		prop.Alpha = val
	}
	return nil
}

func (p *Playback) sampleNodes(seconds float64, locals map[int]PoseNode) error {
	if p.clip.currentInputs {
		return unsupportedCurrent("raw CURRENT clip requires retained CurrentActor execution")
	}
	t, err := p.clip.sequence.localTime(seconds)
	if err != nil {
		return err
	}
	clear(p.nodes)
	maps.Copy(p.nodes, locals)
	for _, b := range p.clip.bindings {
		if err := b.validatePlayback(p.Mesh); err != nil {
			return err
		}
		n, ok := p.nodes[b.node]
		if !ok {
			r := &p.Mesh.rig.geometry.Walk.Records[b.node]
			n = PoseNode{Local: *r.Local, Hidden: p.Mesh.avHidden(b.node, r.Flags)}
		}
		visibility, e := b.sampleNode(&n, t)
		if e != nil {
			return e
		}
		if visibility {
			p.Mesh.writeCutVisibility(b.node, n.Hidden)
		}
		if p.Mesh.animationSource != nil {
			*p.Mesh.rig.geometry.Walk.Records[b.node].Local = n.Local
		}
		p.nodes[b.node] = n
		if b.color != nil {
			if prop := p.Mesh.materials[b.material]; prop != nil {
				if e := b.color.apply(prop, t); e != nil {
					return e
				}
			}
		}
		if b.scalar != nil {
			val, valid, e := b.scalar.sample(t)
			if e != nil {
				return e
			}
			if !valid {
				continue
			}
			if err := p.applyScalar(&b, val); err != nil {
				return err
			}
		}
	}
	for node, visible := range p.visibility {
		n, ok := p.nodes[node]
		if !ok {
			n.Local = *p.Mesh.rig.geometry.Walk.Records[node].Local
		}
		n.Hidden = !visible
		p.Mesh.writeCutVisibility(node, n.Hidden)
		p.nodes[node] = n
	}
	for i, track := range p.clip.emitters {
		sample, e := track.at(t)
		if e != nil {
			return e
		}
		p.Emitters[i] = sample
	}
	return nil
}

func (b *trackBinding) sampleNode(n *PoseNode, t float32) (bool, error) {
	if b.hide == nil && b.visibilityKeys == nil && b.boolSource == nil {
		return false, b.applyTransform(n, t, channel)
	}
	value, visibility, err := b.sampleVisibility(t)
	if err != nil {
		return false, err
	}
	if visibility {
		n.Hidden = value == 0
	}
	return visibility, b.applyTransform(n, t, channel)
}

func (b *trackBinding) sampleVisibility(t float32) (byte, bool, error) {
	if b.boolSource != nil && b.boolSource.timeline {
		return 0, false, unsupportedCurrent("BoolTimeline requires its retained CURRENT input history")
	}
	if b.hide != nil {
		if *b.hide {
			return 0, true, nil
		}
		return 1, true, nil
	}
	if b.visibilityKeys == nil {
		return 0, false, nil
	}

	cursor := 0
	value, err := sourceBoolKey(b.visibilityKeys.Keys, t, &cursor)
	return value, err == nil, err
}
