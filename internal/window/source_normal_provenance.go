//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

type SourceNormalProduction = sourceNormal7Production

func (v SourceNormalProducerWrite) valid() bool {
	return v.Known && v.Backend == sourceNormalProvenanceBackend &&
		v.FormatNamespace == sourceNormalFormatNamespace &&
		v.Context != 0 && v.Owner != 0 && v.Generation > 0 && v.ScopeToken > 0 &&
		v.CommandOwner != 0 && v.CommandFrame >= 0 && v.CommandIndex >= 0 &&
		v.Texture != 0 && v.View != 0 && v.RDTexture != 0 && v.Tracker != 0 &&
		v.WindowViewport != 0
}

func (p *sourceNormal7Production) provenanceOwner() (*sourceRendererFrameOwner, error) {
	if p == nil || p.window == nil || p.renderer == nil || p.frame == nil {
		return nil, errors.New("normal producer has no actual owner")
	}
	r := p.renderer
	if err := r.current(); err != nil {
		return nil, err
	}
	f := r.frame
	if r.window != p.window || f != p.frame || !p.completed ||
		!p.window.drawRunning || p.window.drawFailure != nil || p.progress != p.window.drawFrame ||
		!f.normalEnclosing || !f.beginStored || f.endStored || f.endSlot != nil ||
		p.token <= 0 || p.nonce <= 0 || f.token != p.token || f.nonce != p.nonce ||
		r.normalState != sourceRendererInside || r.offscreenState != 0 ||
		r.groupActive || !r.groupKnown || r.normal7 != nil || r.initializer != nil || r.unframed != nil ||
		r.identity.backend != "rd" || p.reference.kind != sourceRendererPrivateImageGroup ||
		p.reference.window != r.identity.window || p.reference.group == 0 ||
		p.reference.texture == 0 || p.reference.renderTarget == 0 ||
		p.draw.reference != p.reference || !p.draw.called || !p.draw.known ||
		!p.draw.commandFinished || !p.draw.scopeMatches || p.draw.token != p.token ||
		!p.end.known || !p.end.endCompleted || p.end.token != p.token || p.end.nonce != p.nonce {
		return nil, errors.New("normal producer is foreign, stale, failed or outside its callback")
	}
	s := f.last
	if !s.known || s.token != p.token || s.nonce != p.nonce || !s.beginCompleted ||
		s.commandPermitActive ||
		!((s.active && !s.closed && s.contextMatches) || (!s.active && s.closed && s.endCompleted)) {
		return nil, errors.New("normal producer lost its active or last-closed physical scope")
	}
	if !p.draw.provenanceKnown || p.draw.provenanceError != "" || !p.draw.producer.valid() ||
		p.draw.producer.ScopeToken != p.token ||
		p.draw.producer.WindowViewport != SourceWindowRID(p.reference.window) {
		return nil, errors.New("normal producer has no complete native write provenance: " + p.draw.provenanceError)
	}
	return r, nil
}

func (p *sourceNormal7Production) matchProvenance(v SourceNormalProvenance) error {
	if !v.Called || !v.Known || !v.Producer.valid() || !p.draw.provenanceKnown ||
		v.Token != p.token || v.WindowViewport != SourceWindowRID(p.reference.window) ||
		v.Group != SourceGroupRID(p.reference.group) || v.Image != SourceImageRID(p.reference.texture) ||
		v.Producer != p.draw.producer {
		return errors.New("normal provenance changed its producer, recording or public image")
	}
	return nil
}

func (p *sourceNormal7Production) QueryProvenance() (SourceNormalProvenance, error) {
	var out SourceNormalProvenance
	if p == nil || p.window == nil {
		return out, errors.New("nil normal producer")
	}
	if err := p.window.check(); err != nil {
		return out, err
	}
	r, err := p.provenanceOwner()
	if err != nil {
		return out, err
	}
	native, ok := r.native.(*Window)
	if !ok || native != p.window {
		return out, errors.New("actual Window lacks normal provenance transport")
	}
	out, err = native.querySourceNormalProvenance(p.token, p.reference.group)
	_, afterErr := p.provenanceOwner()
	return out, errors.Join(err, p.window.check(), afterErr, p.matchProvenance(out))
}

func (v SourceNormalMaterialBinding) matchProducer(p SourceNormalProducerWrite, expected SourceRSMaterialRID) error {
	if expected == 0 || !v.Called || !v.Known || !v.ExpectationOnly || v.Material != expected ||
		!p.valid() || v.Context != p.Context || v.Owner != p.Owner || v.Generation != p.Generation ||
		v.ScopeToken != p.ScopeToken || v.CommandOwner != p.CommandOwner || v.CommandFrame != p.CommandFrame ||
		v.WindowViewport != p.WindowViewport || v.UniformSet == 0 || v.UniformSetDriver == 0 || v.LayoutShader == 0 {
		return errors.New("normal material expectation changed owner, recording or RS material")
	}
	return nil
}

func (p *sourceNormal7Production) QueryMaterialBinding(material SourceRSMaterialRID) (SourceNormalMaterialBinding, error) {
	var out SourceNormalMaterialBinding
	if p == nil || p.window == nil {
		return out, errors.New("nil normal producer")
	}
	if err := p.window.check(); err != nil {
		return out, err
	}
	r, err := p.provenanceOwner()
	if err != nil {
		return out, err
	}
	if material == 0 {
		return out, errors.New("normal material has no actual RS RID")
	}
	native, ok := r.native.(*Window)
	if !ok || native != p.window {
		return out, errors.New("actual Window lacks normal material transport")
	}
	out, err = native.querySourceNormalMaterialBinding(p.token, material)
	_, afterErr := p.provenanceOwner()
	return out, errors.Join(err, p.window.check(), afterErr, out.matchProducer(p.draw.producer, material))
}

func (s SourceNormalSampleDependency) hasProducerDependency() bool {
	if !s.DependencyPathPresent {
		return s.DependencyAdded && s.DependencyNodeIndex >= 0 &&
			!s.DependencyPathComplete && len(s.DependencyPath) == 0
	}
	if !s.DependencyPathComplete || len(s.DependencyPath) == 0 {
		return false
	}
	if s.DependencyAdded {
		if len(s.DependencyPath) != 1 || s.DependencyNodeIndex < 0 ||
			s.DependencyPath[0].NodeIndex != s.DependencyNodeIndex {
			return false
		}
	} else if s.DependencyNodeIndex != -1 || len(s.DependencyPath) <= 1 {
		return false
	}
	from := s.ProducerCommandIndex
	seen := make(map[int64]struct{}, len(s.DependencyPath))
	for _, edge := range s.DependencyPath {
		if edge.FromCommandIndex != from || edge.FromCommandIndex < 0 ||
			edge.ToCommandIndex <= edge.FromCommandIndex || edge.NodeIndex < 0 {
			return false
		}
		if _, duplicate := seen[edge.NodeIndex]; duplicate {
			return false
		}
		seen[edge.NodeIndex] = struct{}{}
		from = edge.ToCommandIndex
	}
	return from == s.CommandIndex
}

func (v SourceNormalProvenance) MatchSample(material SourceNormalMaterialBinding,
	expectedMaterial SourceRSMaterialRID, parameter string, sampleIndex int) (SourceNormalSampleDependency, error) {
	var zero SourceNormalSampleDependency
	if !v.Called || !v.Known || !v.Producer.valid() || v.Token != v.Producer.ScopeToken ||
		v.WindowViewport != v.Producer.WindowViewport || v.Group == 0 || v.Image == 0 ||
		parameter == "" || sampleIndex < 0 || sampleIndex >= len(v.Samples) {
		return zero, errors.New("normal sample projection lacks a complete named snapshot")
	}
	if err := material.matchProducer(v.Producer, expectedMaterial); err != nil {
		return zero, err
	}
	s, p := v.Samples[sampleIndex], v.Producer
	if !s.Known || !s.hasProducerDependency() || !s.SameImage || s.Texture != p.Texture ||
		s.View == 0 || s.RDTexture == 0 || s.Tracker == 0 || s.DependencyTracker != p.Tracker ||
		s.CommandOwner != p.CommandOwner || s.CommandFrame != p.CommandFrame ||
		s.CommandIndex < 0 || s.ProducerCommandIndex != p.CommandIndex ||
		s.DrawIndex < 0 || s.WindowViewport != p.WindowViewport ||
		s.UniformSet != material.UniformSet || s.UniformSetDriver != material.UniformSetDriver ||
		s.SetIndex != material.SetIndex || s.Shader == 0 || s.ShaderDriver == 0 ||
		s.Pipeline == 0 || s.PipelineDriver == 0 || s.MipCount == 0 || s.LayerCount == 0 ||
		s.FormatNamespace != sourceNormalFormatNamespace {
		return zero, errors.New("normal sample lacks the actual producer edge and material binding")
	}
	matches := 0
	var binding SourceNormalMaterialBindingEntry
	for _, b := range material.Bindings {
		if b.ParameterName == parameter && b.Binding == s.Binding && b.ArrayIndex == s.ArrayIndex {
			matches++
			binding = b
		}
	}
	if matches != 1 || !binding.Known || binding.RDTexture != s.RDTexture ||
		binding.Texture != s.Texture || binding.View != s.View || binding.Tracker != s.Tracker ||
		binding.RootTracker != s.DependencyTracker ||
		binding.Mip != s.Mip || binding.Layer != s.Layer ||
		binding.MipCount != s.MipCount || binding.LayerCount != s.LayerCount ||
		binding.Format != s.Format || binding.FormatNamespace != s.FormatNamespace ||
		binding.Fallback != s.Fallback {
		return zero, errors.New("normal sample does not match the designated actual parameter view")
	}

	s.DependencyPath = append([]SourceNormalDependencyEdge(nil), s.DependencyPath...)
	return s, nil
}
