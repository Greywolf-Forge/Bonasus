package nap

import "errors"

type AdditionalLayer struct {
	Clip     *Clip
	Priority int
}

type layerTarget struct {
	kind     uint8
	node     int
	property int32
	uv       uvBinding
}

const (
	layerVisibility uint8 = iota
	layerTexture
	layerAlpha
)

type layerInput struct {
	clock int
	track *trackBinding
}
type layerChannel struct {
	target   layerTarget
	priority int
	inputs   []layerInput
}
type LayerPlayback struct {
	Mesh      *Pose
	sequences []*KFSequence
	times     []float32
	channels  []layerChannel
	nodes     map[int]PoseNode
}

func (r *Rig) Additional(layers []AdditionalLayer) (*LayerPlayback, error) {
	p := &LayerPlayback{Mesh: r.Instance(), nodes: make(map[int]PoseNode)}
	return p.Replace(layers)
}

func (p *Playback) Additional(layers []AdditionalLayer) (*LayerPlayback, error) {
	return (&LayerPlayback{Mesh: p.Mesh, nodes: p.nodes}).Replace(layers)
}

func (old *LayerPlayback) Replace(layers []AdditionalLayer) (*LayerPlayback, error) {
	p := &LayerPlayback{Mesh: old.Mesh, nodes: old.nodes, times: make([]float32, len(layers))}
	r := p.Mesh.rig
	byTarget := make(map[layerTarget]int)
	for i, layer := range layers {
		c := layer.Clip
		if c == nil || c.rig != r {
			return nil, errors.New("additional sequence needs the same source rig")
		}
		if len(c.emitters) != 0 {
			return nil, errors.New("additional sequence requires the particle emitter mixer")
		}
		p.sequences = append(p.sequences, c.sequence)
		for j := range c.bindings {
			b := &c.bindings[j]
			var dst layerTarget
			switch {
			case b.hide != nil || b.visibilityKeys != nil:
				dst = layerTarget{kind: layerVisibility, node: b.node}
			case b.uv != nil:
				dst = layerTarget{kind: layerTexture, uv: *b.uv}
				p.Mesh.ownTexture(b.uv.property)
			case b.scalar != nil && b.material >= 0:
				dst = layerTarget{kind: layerAlpha, property: b.material}
			default:
				return nil, errors.New("additional sequence has an unbound controller family")
			}
			index, ok := byTarget[dst]
			if !ok {
				index = len(p.channels)
				byTarget[dst] = index
				p.channels = append(p.channels, layerChannel{target: dst, priority: layer.Priority})
			}
			target := &p.channels[index]
			if layer.Priority < target.priority {
				continue
			}
			if layer.Priority > target.priority {
				target.priority = layer.Priority
				target.inputs = target.inputs[:0]
			}
			target.inputs = append(target.inputs, layerInput{i, b})
		}
	}
	return p, nil
}

func (p *LayerPlayback) At(seconds float64) error {
	for i, s := range p.sequences {
		t, e := s.localTime(seconds)
		if e != nil {
			return e
		}
		p.times[i] = t
	}
	for _, c := range p.channels {
		var value float32
		weight := 1 / float32(len(c.inputs))
		for _, input := range c.inputs {
			b, t := input.track, p.times[input.clock]
			var sampled float32
			switch {
			case b.hide != nil:
				if !*b.hide {
					sampled = 1
				}
			case b.visibilityKeys != nil:
				if visibilityAt(b.visibilityKeys, t) {
					sampled = 1
				}
			default:
				var err error
				sampled, err = b.scalar.at(t)
				if err != nil {
					return err
				}
			}
			value += sampled * weight
		}
		if !finite32(value) {
			return errors.New("nonfinite additional layer sample")
		}
		switch dst := c.target; dst.kind {
		case layerVisibility:
			n := dst.node
			p.nodes[n] = PoseNode{Local: *p.Mesh.rig.geometry.Walk.Records[n].Local, Hidden: value < 0.5}
		case layerTexture:
			if err := dst.uv.apply(p.Mesh, value); err != nil {
				return err
			}
		case layerAlpha:
			if m := p.Mesh.materials[dst.property]; m != nil {
				m.Alpha = value
			}
		}
	}
	return p.Mesh.Apply(p.nodes)
}
