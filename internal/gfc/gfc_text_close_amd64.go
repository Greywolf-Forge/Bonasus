// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (t *GFCText) Destroy() error {
	if t == nil {
		return errors.New("GFC text terminal has no wrapper")
	}
	if t.constructorError != nil {
		return t.constructorError
	}
	if !t.constructed || t.camera == nil {
		return errors.New("GFC text terminal requires its completed embedded constructor")
	}
	if t.destroyed {
		return nil
	}
	if !t.closeStarted {
		if t.companion != nil || !t.root.IsNull() || !t.managerKnownNull ||
			!t.labelKnownNull || !t.entryKnownNull || t.textIdentity != gfcWideStringEmpty {
			return errors.New("GFC text terminal requires the source-empty member profile")
		}
		t.closeStarted = true

		t.root = nap.CurrentAVReference{}

	}
	if err := t.camera.Destroy(); err != nil {
		return err
	}
	t.destroyed = true
	return nil
}
