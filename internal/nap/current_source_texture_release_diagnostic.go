// SPDX-License-Identifier: MIT
package nap

import "fmt"

type CurrentSourceTextureReleaseDiagnostic struct {
	SourceID      string
	ResidentID    string
	ReplacementID string
	Reason        string
}

type CurrentSourceTextureReleaseObserver interface {
	ObserveSourceTextureRelease(CurrentSourceTextureReleaseDiagnostic)
}

func (r CurrentSourceTextureReference) DiagnosticIdentity() string {
	return fmt.Sprintf("%p", r.source)
}

func (o *CurrentSourceTextureObservation) DiagnosticIdentity() string {
	if o == nil {
		return "0x0"
	}
	return fmt.Sprintf("%p", o.identity)
}

func (o *CurrentSourceTextureKnownObservation) DiagnosticIdentity() string {
	if o == nil {
		return "0x0"
	}
	return fmt.Sprintf("%p", o.identity)
}

func sourceResidentDiagnosticIdentity(resident CurrentSourceTextureResident) string {
	if resident == nil {
		return "0x0"
	}
	return fmt.Sprintf("%p", resident)
}

func (t *currentSourceTexture) releaseResident(resident, replacement CurrentSourceTextureResident, reason string) error {
	if observer, ok := resident.(CurrentSourceTextureReleaseObserver); ok {
		enabled := true
		if control, ok := resident.(interface{ SourceTextureReleaseDiagnostics() bool }); ok {
			enabled = control.SourceTextureReleaseDiagnostics()
		}
		if enabled {
			observer.ObserveSourceTextureRelease(CurrentSourceTextureReleaseDiagnostic{
				SourceID:      fmt.Sprintf("%p", t),
				ResidentID:    sourceResidentDiagnosticIdentity(resident),
				ReplacementID: sourceResidentDiagnosticIdentity(replacement),
				Reason:        reason,
			})
		}
	}
	return resident.ReleaseSourceTexture()
}
