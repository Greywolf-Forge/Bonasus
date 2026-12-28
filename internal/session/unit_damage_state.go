// SPDX-License-Identifier: MIT
package session

func unitDamageOverrideActive(value float32) bool {
	return !(value < 0 || value > 1)
}

type unitDamageCalls struct {
	Combat     func() (bool, error)
	Timer      func() (int32, error)
	Flags      func() uint32
	Desired    func() (int32, error)
	Active     func() (int, error)
	Additional func() error
	Ordinary   func(desired int32, active int) error
}

func runUnitDamage(value float32, c unitDamageCalls) error {
	override := unitDamageOverrideActive(value)
	combat, err := c.Combat()
	if err != nil {
		return err
	}
	ordinary := false
	if !combat {
		timer, err := c.Timer()
		if err != nil {
			return err
		}
		if timer < 1 {
			ordinary = c.Flags()&0x800 == 0
		}
	}
	if !ordinary && !override {
		return nil
	}
	desired, err := c.Desired()
	if err != nil {
		return err
	}
	active, err := c.Active()
	if err != nil {
		return err
	}
	if active == 1 {
		if err := c.Additional(); err != nil {
			return err
		}
	}
	if override {
		return nil
	}
	return c.Ordinary(desired, active)
}
