// SPDX-License-Identifier: MIT
package nap

type CurrentNativeObjectRuntime interface {
	ConstructNativeObject(occurrence int) error
	CopyNativeGeometryBase(occurrence int) error
	CopyNativeObjectNET(occurrence int) error
	CopyNativeObjectMembers(occurrence int, copyAV func(CurrentAVReference) (CurrentAVReference, error)) error
	ProcessNativeObjectMembers(occurrence int, processAV func(CurrentAVReference) error, lookupAV func(CurrentAVReference) (CurrentAVReference, bool, error)) error
	FinishNativeObjects() error
}
