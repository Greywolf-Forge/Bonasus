// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type gfcWideStringIdentity uint8

const (
	gfcWideStringUnknown gfcWideStringIdentity = iota
	gfcWideStringEmpty
)

type GFCText struct {
	companion *ffontCompanion
	root      nap.CurrentAVReference
	camera    *nap.CurrentEmbeddedCamera

	managerKnownNull bool
	labelKnownNull   bool
	entryKnownNull   bool
	textIdentity     gfcWideStringIdentity

	constructorError error
	constructed      bool
	closeStarted     bool
	destroyed        bool
}

func AllocateGFCText(tree *nap.CurrentTree) (*GFCText, error) {
	t := &GFCText{}
	t.companion = nil
	t.root = nap.CurrentAVReference{}
	var err error
	t.camera, err = tree.NewEmbeddedCamera()
	if err != nil {
		t.constructorError = fmt.Errorf("GFC text embedded Camera constructor: %w", err)
		return t, t.constructorError
	}
	if t.camera == nil {
		t.constructorError = errors.New("GFC text embedded Camera constructor returned no storage")
		return t, t.constructorError
	}

	t.managerKnownNull = true
	t.labelKnownNull = true
	t.entryKnownNull = true
	t.textIdentity = gfcWideStringEmpty
	t.constructed = true
	return t, nil
}

func (t *GFCText) Root() (nap.CurrentAVReference, error) {
	if t == nil {
		return nap.CurrentAVReference{}, errors.New("GFC text root has no wrapper")
	}
	if t.constructorError != nil {
		return nap.CurrentAVReference{}, t.constructorError
	}
	if !t.constructed || t.closeStarted || t.destroyed {
		return nap.CurrentAVReference{}, errors.New("GFC text root requires a live constructed wrapper")
	}
	return t.root, nil
}
