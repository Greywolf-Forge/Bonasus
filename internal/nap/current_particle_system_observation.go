// SPDX-License-Identifier: MIT
package nap

type CurrentParticleDataActiveCount interface {
	ParticleDataActiveCount(CurrentParticleDataReference) (uint16, error)
}

func (r CurrentAVReference) IsParticleSystem() (bool, error) {
	life, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return false, err
	}
	if life.terminal || life.retired {
		return false, unsupportedCurrent("System RTTI read reached a terminal AV")
	}
	return r.node.particle(), nil
}

func (r CurrentAVReference) ParticleSystemActiveCount() (uint16, error) {
	matches, err := r.IsParticleSystem()
	if err != nil {
		return 0, err
	}
	if !matches || r.node.particleLifetime == nil || r.node.geometry == nil ||
		r.node.geometry.particleData == nil {
		return 0, unsupportedCurrent("particle count requires its actual System and B4 slot")
	}
	reference := r.node.geometry.particleData.Borrow()
	members, err := reference.Members()
	if err != nil {
		return 0, err
	}
	reader, ok := members.(CurrentParticleDataActiveCount)
	if !ok {
		return 0, unsupportedCurrent("particle count lacks its live typed Data receiver")
	}
	return reader.ParticleDataActiveCount(reference)
}

func (s *CurrentTree) LegacyParticleActive(item CurrentDrawObject) (uint16, error) {
	if s == nil || !s.valid(item.Object) || !item.LegacyParticle {
		return 0, unsupportedCurrent("legacy particle count requires its reached occurrence")
	}
	node := s.nodes[item.Object]
	if node == nil || node.geometry == nil || node.geometry.data == nil || node.geometry.data.legacyParticles == nil {
		return 0, unsupportedCurrent("legacy particle count requires its actual Data")
	}
	return node.geometry.data.legacyParticles.active, nil
}
