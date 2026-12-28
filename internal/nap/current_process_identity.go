// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) RequireProcess(process *EffectIssuer) error {
	if s == nil {
		return unsupportedCurrent("CURRENT process check has no tree receiver")
	}
	if s.observation {
		return unsupportedCurrent("CURRENT process check rejects an immutable observation")
	}
	if process == nil || process.next.Load() < 1 {
		return unsupportedCurrent("CURRENT process check has no initialized process owner")
	}
	if s.effects == nil {
		return unsupportedCurrent("CURRENT process check rejects an unbound metadata tree")
	}
	if s.effects != process {
		return unsupportedCurrent("CURRENT tree belongs to a different process owner")
	}
	return nil
}
