// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) ReadCurrentProcessTextureMatrix() ([9]float32, error) {
	if s == nil || s.effects == nil || s.effects.next.Load() < 1 {
		return [9]float32{}, unsupportedCurrent("rotation basis requires an active process")
	}
	return s.effects.ConstructionProfile().TextureMatrix, nil
}
