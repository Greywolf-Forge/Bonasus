//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

type WaterRecordingReport struct {
	Incarnation            uint32
	Ordinal, DrawBegun     uint64
	TargetSide             uint32
	Material               SourceRSMaterialRID
	Reflection, Refraction WaterRecordedEdge
}

type WaterRecordedEdge struct {
	Parameter                                   string
	Operations, ProducerCommand, DependencyNode int64
	CommandFrame, Command, Draw                 int64
	Indirect                                    bool
	Pipeline                                    SourceRDPipelineRID
	UniformSet                                  SourceRDUniformSetRID
	SetIndex, Binding, ArrayIndex               uint32
	ProducerTexture, SampleTexture              SourceRDTextureRID
	ProducerFormat, SampleFormat                uint32

	DependencyAdded                               bool
	DependencyPathPresent, DependencyPathComplete bool
	DependencyPath                                []SourceNormalDependencyEdge
}

func (l *Land) completedWaterRecording() (*fullWaterMaterial, *currentWaterRecording) {
	f, w := l.fullWater, l.window
	if f == nil || w == nil || f.retiring || f.failure != nil || w.drawFailure != nil {
		return nil, nil
	}
	r := f.recorded
	if r == nil || !r.endChecked || r.owner != l || r.publication == nil ||
		r.publication != f.applied || r.publication != l.appliedUnits.publication ||
		f.frame != r.publication.Frame || r.consumer == nil || r.consumer != w.drawConsumer ||
		r.roles[0].progress != w.drawFrame || r.roles[1].progress != w.drawFrame {
		return nil, nil
	}
	return f, r
}

func (l *Land) waterRecordingReport() *WaterRecordingReport {
	f, r := l.completedWaterRecording()
	if r == nil || r.witness.material == 0 {
		return nil
	}
	w := l.window

	out := &WaterRecordingReport{
		Incarnation: f.frame.Incarnation, Ordinal: f.frame.Ordinal, DrawBegun: w.drawFrame.Begun,
		TargetSide: f.source.Plan.TargetSide, Material: r.witness.material,
	}
	for i, edge := range [...]*WaterRecordedEdge{&out.Reflection, &out.Refraction} {
		d, s := r.roles[i].draw, r.witness.samples[i]
		*edge = WaterRecordedEdge{
			Parameter: waterSamplerNames()[i], Operations: d.operationsCompleted,
			ProducerCommand: d.producer.CommandIndex, DependencyNode: s.DependencyNodeIndex,
			CommandFrame: s.CommandFrame, Command: s.CommandIndex, Draw: s.DrawIndex, Indirect: s.Indirect,
			Pipeline: s.Pipeline, UniformSet: s.UniformSet,
			SetIndex: s.SetIndex, Binding: s.Binding, ArrayIndex: s.ArrayIndex,
			ProducerTexture: d.producer.RDTexture, SampleTexture: s.RDTexture,
			ProducerFormat: d.producer.Format, SampleFormat: s.Format,
			DependencyAdded: s.DependencyAdded, DependencyPathPresent: s.DependencyPathPresent,
			DependencyPathComplete: s.DependencyPathComplete,
			DependencyPath:         append([]SourceNormalDependencyEdge(nil), s.DependencyPath...),
		}
	}
	return out
}
