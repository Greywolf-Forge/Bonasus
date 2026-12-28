//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "spatial_domain.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

const (
	sourceDisplayDomainUniform = "x5_source_display_domain"
	sourceDisplayTargetMeta    = "x5_source_display_domain_v1"
	sourceDisplayAdapterMeta   = "x5_source_display_adapter_v1"
)

type sourceDisplayTargetProfile uint8

const (
	sourceDisplayLegacy sourceDisplayTargetProfile = iota
	sourceDisplayMIXProfile
	sourceDisplayMIXSrcAlphaADD
	sourceDisplayMIXTypedADD
)

func (p sourceDisplayTargetProfile) requiresUNORM8() bool {
	return p == sourceDisplayMIXSrcAlphaADD || p == sourceDisplayMIXTypedADD
}

func (p sourceDisplayTargetProfile) admitsEnvironmentADD() bool {
	return p == sourceDisplayMIXSrcAlphaADD || p == sourceDisplayMIXTypedADD
}

func (l *Land) selectedSourceDisplayProfile() (sourceDisplayTargetProfile, error) {
	if (l.sourceDisplayMIX && l.sourceDisplaySrcAlphaADD) ||
		(l.sourceDisplayTypedADD && (l.sourceDisplayMIX || l.sourceDisplaySrcAlphaADD)) {
		return sourceDisplayLegacy, errors.New("conflicting source display target profiles")
	}
	if l.sourceDisplayTypedADD {
		return sourceDisplayMIXTypedADD, nil
	}
	if l.sourceDisplaySrcAlphaADD {
		return sourceDisplayMIXSrcAlphaADD, nil
	}
	if l.sourceDisplayMIX {
		return sourceDisplayMIXProfile, nil
	}
	return sourceDisplayLegacy, nil
}

func (l *Land) SelectSourceDisplayMIX() error {
	return l.selectSourceDisplayProfile(sourceDisplayMIXProfile)
}

func (l *Land) SelectSourceDisplayMIXWithSrcAlphaADD() error {
	return l.selectSourceDisplayProfile(sourceDisplayMIXSrcAlphaADD)
}

func (l *Land) SelectSourceDisplayMIXWithTypedADD() error {
	return l.selectSourceDisplayProfile(sourceDisplayMIXTypedADD)
}

func (l *Land) selectSourceDisplayProfile(profile sourceDisplayTargetProfile) error {
	if l == nil || l.window == nil || l.root == nil {
		return errors.New("source display profile requires the existing live Land owner")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	if l.units != nil {
		return errors.New("source display profile must be selected before target creation")
	}
	if profile != sourceDisplayMIXProfile && profile != sourceDisplayMIXSrcAlphaADD && profile != sourceDisplayMIXTypedADD {
		return errors.New("invalid source display target profile selection")
	}
	selected, err := l.selectedSourceDisplayProfile()
	if err != nil {
		return err
	}
	if selected != sourceDisplayLegacy && selected != profile {
		return errors.New("source display target profile was already selected")
	}
	l.sourceDisplayMIX = profile == sourceDisplayMIXProfile
	l.sourceDisplaySrcAlphaADD = profile == sourceDisplayMIXSrcAlphaADD
	l.sourceDisplayTypedADD = profile == sourceDisplayMIXTypedADD
	return nil
}

func (w *Window) configureSourceDisplayTarget(port nodeRef, profile sourceDisplayTargetProfile) (sourceDisplayTargetProfile, error) {
	actual, err := w.RendererIdentity()
	if err != nil {
		return sourceDisplayLegacy, err
	}
	if profile > sourceDisplayMIXTypedADD {
		return sourceDisplayLegacy, errors.New("invalid source display target profile")
	}
	if profile.requiresUNORM8() && (actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan") {
		return sourceDisplayLegacy, errors.New("source display typed ADD requires the actual Forward+ Vulkan renderer")
	}
	if actual.Backend != RendererForwardPlus {
		profile = sourceDisplayLegacy
	}
	return profile, w.setSourceDisplayTargetProfile(port, profile)
}

func (w *Window) setSourceDisplayTargetProfile(port nodeRef, profile sourceDisplayTargetProfile) error {
	if profile > sourceDisplayMIXTypedADD {
		return errors.New("invalid source display target profile")
	}
	var failure C.x5_win_error

	if C.x5_source_display_target_configure_profile(w.native, unsafe.Pointer(port), C.int(profile), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (w *Window) setSourceDisplayTarget(port nodeRef, domain bool) error {
	var enabled C.int
	if domain {
		enabled = 1
	}
	var failure C.x5_win_error
	if C.x5_source_display_target_configure(w.native, unsafe.Pointer(port), enabled, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (w *Window) validateSourceDisplayTargets() error {
	check := func(port nodeRef, expected sourceDisplayTargetProfile) error {
		var failure C.x5_win_error
		if C.x5_source_display_target_validate_profile(w.native, unsafe.Pointer(port), C.int(expected), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		return nil
	}
	if w.gui != nil {
		if err := w.gui.validateSpatialTargets(); err != nil {
			return fmt.Errorf("GUI spatial target: %w", err)
		}
	}
	for _, held := range w.privateSceneTargets {
		if held == nil || held.pool == nil || held.pool.w != w || !held.ready || held.port == nil {
			return errors.New("PrivateScene target has an unfinished native owner")
		}
		port, err := held.borrow.resolve(w)
		if err != nil {
			return fmt.Errorf("PrivateScene source display target: %w", err)
		}
		if port != held.port {
			return errors.New("PrivateScene source display target changed its native identity")
		}
		if err := check(port, held.borrow.profile); err != nil {
			return fmt.Errorf("PrivateScene source display target: %w", err)
		}
	}
	for land := range w.liveLands {
		if land.units != nil && (land.sourceDisplayMIX || land.sourceDisplaySrcAlphaADD || land.sourceDisplayTypedADD) {
			if err := check(land.units.port, land.units.sourceDisplayProfile); err != nil {
				return fmt.Errorf("world source display target: %w", err)
			}
		}
	}
	for _, view := range w.plotViews {
		if !view.sourceDisplayDomain {
			continue
		}

		if err := check(view.port, view.sourceDisplayProfile); err != nil {
			return fmt.Errorf("retained plot source display target: %w", err)
		}
	}
	return nil
}

func (w *Window) requestSourceDisplayUNORM8(target spatialTargetBorrow, enabled bool) error {
	port, err := target.resolve(w)
	if err != nil {
		return err
	}
	if !target.domain {
		return errors.New("source-display UNORM8 requires a paired target borrow")
	}
	if !enabled && target.profile.requiresUNORM8() {
		return errors.New("source display typed ADD target requires UNORM8 until retirement")
	}
	var requested C.int
	if enabled {
		requested = 1
	}
	var failure C.x5_win_error
	if C.x5_source_display_target_request_unorm8(w.native, unsafe.Pointer(port), requested, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (w *Window) sourceDisplayUNORM8Effective(target spatialTargetBorrow) (bool, error) {
	port, err := target.resolve(w)
	if err != nil {
		return false, err
	}
	if !target.domain {
		return false, errors.New("source-display UNORM8 requires a paired target borrow")
	}
	var effective C.int
	var failure C.x5_win_error
	if C.x5_source_display_target_unorm8_effective(w.native, unsafe.Pointer(port), &effective, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return effective != 0, nil
}
