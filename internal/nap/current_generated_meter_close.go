// SPDX-License-Identifier: MIT
package nap

type currentHealthClosePhase uint8

const (
	currentHealthLive currentHealthClosePhase = iota
	currentHealthHide
	currentHealthContainer
	currentHealthBillboard
	currentHealthClosed
)

func (m *CurrentMeterModel) Close() error {
	if m == nil || m.closePhase == currentHealthClosed {
		return nil
	}
	if err := m.closeContainer(); err != nil {
		return err
	}
	m.tree = nil
	m.closePhase = currentHealthClosed
	return nil
}

func (m *CurrentMeterModel) closeContainer() error {
	if m == nil || !m.meterConstructed || m.tree == nil {
		return unsupportedCurrent("meter Close requires its completed physical constructor")
	}
	if m.closeFailure != nil {
		return m.closeFailure
	}
	if m.closePhase == currentHealthLive {

		m.hidden = true
		m.closePhase = currentHealthHide
	}
	if m.closePhase == currentHealthHide {
		if err := m.tree.Hide(m.container, true); err != nil {
			return err
		}
		m.closePhase = currentHealthContainer
	}
	if m.closePhase == currentHealthContainer {
		if err := m.closeAV(m.container); err != nil {
			return err
		}

		m.geometry, m.container = -1, -1
		m.closePhase = currentHealthBillboard
	}
	return nil
}

func (m *CurrentMeterModel) closeAV(object int) error {
	if m.closeOutput == nil {
		output, err := m.tree.detachAVOutput(object)
		if err != nil {

			m.closeFailure = err
			return err
		}
		m.closeOutput = output
	}
	if m.closeOutput != nil {

		if err := releaseCurrentAV(m.closeOutput); err != nil {
			return err
		}
		m.closeOutput = nil
	}
	return nil
}
