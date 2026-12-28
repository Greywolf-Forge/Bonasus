// SPDX-License-Identifier: MIT
package nap

import "errors"

func (r *Rig) PrivateEnvironment() (*Pose, error) {
	view, _, err := r.modelScope()
	if err != nil {
		return nil, err
	}
	return view.Instance(), nil
}

type PrivateMotion struct {
	pose  *Pose
	clip  *Playback
	local *InlinePlayback
}

func (p *Pose) StartPrivateMotion(clip *Playback, cache *InlineTimeCache) (PrivateMotion, error) {
	if p == nil || p.rig == nil || p.current != nil || clip != nil && clip.Mesh != p {
		return PrivateMotion{}, errors.New("private animation requires the active preview pose")
	}
	m := PrivateMotion{pose: p, clip: clip}
	if len(p.rig.EmbeddedClocks()) != 0 {
		src, err := p.rig.modelChannels()
		if err != nil {
			return PrivateMotion{}, err
		}
		if len(src.channels) != 0 {
			m.local = src.bindInstance(nil, p)
		}
	}
	if err := m.Sample(0, cache); err != nil {
		return PrivateMotion{}, err
	}

	var nodes, embedded map[int]PoseNode
	if m.local != nil {
		nodes = m.local.nodes
	}
	if m.clip != nil {
		nodes, embedded = m.clip.nodes, nodes
	}
	if err := p.applyPrivateCuts(nodes, embedded); err != nil {
		return PrivateMotion{}, err
	}
	return m, nil
}

func (m PrivateMotion) Animated() bool { return m.local != nil || m.clip != nil }

func (m PrivateMotion) Sample(seconds float64, cache *InlineTimeCache) error {
	var nodes map[int]PoseNode
	if m.local != nil {
		if err := m.local.Sample(float32(seconds), cache); err != nil {
			return err
		}
		nodes = m.local.nodes
	}
	if m.clip != nil {
		return m.clip.at(seconds, nodes)
	}
	return m.pose.Apply(nodes)
}
