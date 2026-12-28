//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/fxcontract"
)

const (
	waterRDBaseRGBA8     = 36
	waterRDViewRGBA8SRGB = 42
)

type waterSampleDraw struct {
	owner                                   uint64
	frame, command, draw                    int64
	indirect                                bool
	shader                                  SourceRDShaderRID
	pipeline                                SourceRDPipelineRID
	set                                     SourceRDUniformSetRID
	shaderDriver, pipelineDriver, setDriver uint64
	setIndex                                uint32
}

func waterConsumerDraw(d SourceNormalSampleDependency) waterSampleDraw {
	return waterSampleDraw{
		owner: d.CommandOwner, frame: d.CommandFrame, command: d.CommandIndex, draw: d.DrawIndex, indirect: d.Indirect,
		shader: d.Shader, pipeline: d.Pipeline, set: d.UniformSet,
		shaderDriver: d.ShaderDriver, pipelineDriver: d.PipelineDriver, setDriver: d.UniformSetDriver, setIndex: d.SetIndex,
	}
}

func waterProducerWrite(p SourceNormalProducerWrite) (fxcontract.WaterProducerWriteV2, error) {
	if !p.valid() || p.Format != waterRDBaseRGBA8 || p.Mip != 0 || p.Layer != 0 {
		return fxcontract.WaterProducerWriteV2{}, errors.New("Water producer lacks the actual RGBA8 base write")
	}
	got := fxcontract.WaterProducerWriteV2{
		Recording:    fxcontract.WaterRecordingV2{Backend: p.Backend, Context: p.Context, Owner: p.Owner, Generation: uint64(p.Generation), ScopeToken: uint64(p.ScopeToken)},
		CommandOwner: p.CommandOwner, CommandIndex: uint64(p.CommandIndex), Texture: p.Texture, Tracker: p.Tracker, Mip: p.Mip, Layer: p.Layer,
	}
	return got, nil
}

func checkWaterWrite(p SourceNormalProducerWrite, want *fxcontract.WaterProducerWriteV2) error {
	got, err := waterProducerWrite(p)
	if err != nil {
		return err
	}
	if want == nil || got != *want {
		return errors.New("Water recording differs from its prepared producer")
	}
	return nil
}

type waterSampleRows [2]map[SourceRDUniformSetRID][]int

func indexWaterSamples(roles *[2]SourceNormalProvenance, target sourceViewportTarget) waterSampleRows {
	var out waterSampleRows
	for i := range roles {
		out[i] = make(map[SourceRDUniformSetRID][]int)
		for j, d := range roles[i].Samples {

			if !target.matches(d) {
				continue
			}
			out[i][d.UniformSet] = append(out[i][d.UniformSet], j)
		}
	}
	return out
}

type waterSampleWitness struct {
	material SourceRSMaterialRID
	samples  [2]SourceNormalSampleDependency
}

func (rows waterSampleRows) match(roles *[2]SourceNormalProvenance, material SourceNormalMaterialBinding, rid SourceRSMaterialRID) (waterSampleWitness, error) {
	var zero waterSampleWitness
	if roles[0].Group == roles[1].Group || roles[0].Image == roles[1].Image ||
		roles[0].Producer.View == roles[1].Producer.View || roles[0].Producer.RDTexture == roles[1].Producer.RDTexture ||
		roles[0].Producer.Texture == roles[1].Producer.Texture || roles[0].Producer.Tracker == roles[1].Producer.Tracker {
		return zero, errors.New("Water roles alias the same physical producer")
	}
	var found waterSampleWitness
	mirror := make(map[waterSampleDraw]SourceNormalSampleDependency)
	for i, name := range waterSamplerNames() {
		if err := material.matchProducer(roles[i].Producer, rid); err != nil {
			return zero, err
		}
		for _, j := range rows[i][material.UniformSet] {
			s, err := roles[i].MatchSample(material, rid, name, j)
			if err != nil {
				return zero, err
			}
			if s.Fallback || s.Format != waterRDViewRGBA8SRGB || s.Mip != 0 || s.Layer != 0 || s.MipCount != 1 || s.LayerCount != 1 {
				return zero, errors.New("Water consumer used fallback or the wrong color view")
			}
			key := waterConsumerDraw(s)
			if i == 0 {
				mirror[key] = s
				continue
			}
			a, ok := mirror[key]
			if !ok {
				continue
			}
			if a.Binding == s.Binding && a.ArrayIndex == s.ArrayIndex {
				return zero, errors.New("Water sampler roles share a descriptor coordinate")
			}
			if a.View == s.View || a.RDTexture == s.RDTexture || a.Tracker == s.Tracker {
				return zero, errors.New("Water samplers alias the same physical view")
			}
			if found.material == 0 {
				found = waterSampleWitness{material: rid, samples: [2]SourceNormalSampleDependency{a, s}}
			}
		}
	}
	if found.material == 0 && (len(mirror) > 0 || len(rows[1][material.UniformSet]) > 0) {
		return zero, errors.New("Water material lacks both dependencies on a common draw")
	}
	return found, nil
}
