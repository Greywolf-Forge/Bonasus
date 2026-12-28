// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"errors"
)

type CurrentSourceView struct {
	stream *currentSourceStream
	rig    *Rig
	Path   string
	Data   []byte
	Header NIFContainerHeader
	Walk   *NIFRecordWalk
}

func (v CurrentSourceView) DetachedAVRoots() []int32 {
	if v.rig == nil || v.Walk == nil || len(v.Walk.Roots) == 0 {
		return nil
	}
	var roots []int32
	for record := range v.rig.detachedAVRoots(int(v.Walk.Roots[0].Value)) {
		roots = append(roots, int32(record))
	}
	return roots
}

func (r *Rig) detachedAVRoots(primary int) func(func(int) bool) {
	return func(yield func(int) bool) {
		for id, record := range r.geometry.Walk.Records {
			if id != primary && record.Local != nil && r.graph[id].parent < 0 && !yield(id) {
				return
			}
		}
	}
}

type CurrentSourceRuntimeResolver func(CurrentSourceView) (CurrentRuntimeFactory, error)

func (p *EffectIssuer) LoadSourceBytesWithRuntimeResolver(data []byte, path string, clock *InlineTimeCache, resolve CurrentSourceRuntimeResolver) (*CurrentImport, error) {
	return p.loadSourceBytesResolved(data, path, false, clock, nil, resolve)
}

func (v CurrentSourceView) InstanceControls(rig *InlineRig) (*InlinePlayback, error) {
	if v.stream == nil || v.stream.closed || v.Walk == nil || rig == nil {
		return nil, errors.New("SOURCE controls require the active acquisition and InlineRig")
	}
	records := rig.sourceRecords
	same := len(records) > 0 && len(records) == len(v.Walk.Records) && &records[0] == &v.Walk.Records[0]
	if !same && rig.rig != nil {
		same = bytes.Equal(rig.rig.sourceData, v.Data) && len(rig.rig.geometry.Walk.Records) == len(v.Walk.Records)
	}
	if !same {
		return nil, errors.New("SOURCE controls belong to another record namespace")
	}
	return v.stream.instanceControls(rig)
}

func (s *currentSourceStream) instanceControls(rig *InlineRig) (*InlinePlayback, error) {
	if s == nil || s.closed || rig == nil {
		return nil, errors.New("SOURCE controls lack their active stream")
	}
	for id := range rig.materials {
		if id < 0 || int(id) >= len(s.records) || s.records[id].property == nil || s.records[id].property.material == nil || s.records[id].property.terminal {
			return nil, errors.New("SOURCE controls material has no live physical factory receiver")
		}
	}
	for id := range rig.textures {
		if id < 0 || int(id) >= len(s.records) || s.records[id].texturing == nil {
			return nil, errors.New("SOURCE controls texture has no physical factory receiver")
		}
		if s.records[id].texturing.current.terminal {
			return nil, errors.New("SOURCE controls texture is terminal")
		}
	}
	p := rig.instanceWithTexturing(s)
	if err := s.bindPhysicalControllers(p); err != nil {
		return nil, err
	}
	return p, nil
}

func (a *CurrentAssets) LoadSourceBytesForCaller(data []byte, path string, resolve CurrentSourceRuntimeResolver, caller CurrentSourceCaller) (*CurrentImport, error) {
	if a == nil || a.issuer == nil {
		return nil, errors.New("SOURCE byte import requires a mounted owner")
	}
	return a.issuer.loadSourceBytesResolvedOwned(data, path, false, a.clock, nil, resolve, a, caller, nil, nil)
}
