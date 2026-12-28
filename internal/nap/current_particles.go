// SPDX-License-Identifier: MIT
package nap

type CurrentParticleOccurrence struct {
	Import     *CurrentImport
	Occurrence int
}

func (s *CurrentTree) ParticleOccurrences() []CurrentParticleOccurrence {
	var result []CurrentParticleOccurrence
	var walk func(int)
	walk = func(id int) {
		n := s.nodes[id]
		if n.particle() {
			result = append(result, CurrentParticleOccurrence{n.origin, n.occurrence})
		}
		for _, child := range n.children {
			if child >= 0 {
				walk(child)
			}
		}
	}
	if s.valid(s.root) {
		walk(s.root)
	}
	return result
}
