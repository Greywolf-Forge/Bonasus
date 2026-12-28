// SPDX-License-Identifier: MIT
package presentation

func (v *UnitAnimationPath) Destroy() error {
	if v == nil || v.CurrentAnimationWrapper == nil {
		return nil
	}
	if v.actor == nil {
		return v.CurrentAnimationWrapper.Destroy()
	}
	if err := v.CurrentAnimationWrapper.Destroy(); err != nil {
		return err
	}
	v.current, v.definition = nil, nil
	return nil
}
