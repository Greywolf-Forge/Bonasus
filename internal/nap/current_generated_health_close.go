// SPDX-License-Identifier: MIT
package nap

func (m *CurrentHealthModel) Close() error {
	if m == nil || m.closePhase == currentHealthClosed {
		return nil
	}
	if !m.constructed || m.tree == nil {
		return unsupportedCurrent("health Close requires its completed physical constructor")
	}
	if err := m.closeContainer(); err != nil {
		return err
	}
	if m.closePhase == currentHealthBillboard {
		if err := m.closeAV(m.root); err != nil {
			return err
		}

		m.root = -1
		m.tree = nil
		m.closePhase = currentHealthClosed
	}
	return nil
}
