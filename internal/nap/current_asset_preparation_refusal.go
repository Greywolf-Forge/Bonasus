// SPDX-License-Identifier: MIT
package nap

import "fmt"

type CurrentParticleModifierUpdateGap struct {
	record int32
	kind   string
}

func CurrentParticleModifierUpdateUnavailable(record int32, kind string) error {
	return &CurrentParticleModifierUpdateGap{record: record, kind: kind}
}
func (e *CurrentParticleModifierUpdateGap) Record() int32 { return e.record }
func (e *CurrentParticleModifierUpdateGap) Kind() string  { return e.kind }
func (e *CurrentParticleModifierUpdateGap) Error() string {
	if e.kind == "NiPSysMeshUpdateModifier" {
		return fmt.Sprintf("particle modifier %d needs mesh update initialization", e.record)
	}
	return fmt.Sprintf("particle modifier %d has no supported initialization callback for %s", e.record, e.kind)
}

type CurrentAssetPreparationRefusal struct {
	nameRequests []*currentAssetNameRequest
	cause        error
	info         CurrentAssetPreparationRefusalInfo
	certified    bool
}

type CurrentAssetPreparationRefusalInfo struct {
	Path      string
	Reference AssetRef
	Record    int32
	Receiver  string
	Operation string
	Prefix    string
	Cause     string
}

func (e *CurrentAssetPreparationRefusal) Error() string {
	if e == nil || e.cause == nil {
		return "uncertified CURRENT preparation refusal"
	}
	return e.cause.Error()
}
func (e *CurrentAssetPreparationRefusal) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func CurrentAssetPreparationIsolation(err error) (CurrentAssetPreparationRefusalInfo, bool) {
	e, ok := err.(*CurrentAssetPreparationRefusal)
	if !ok || e == nil || !e.certified || e.cause == nil {
		return CurrentAssetPreparationRefusalInfo{}, false
	}
	return e.info, true
}

func singleCurrentPreparationGap(err error) (*CurrentParticleModifierUpdateGap, bool) {

	for depth := 0; err != nil && depth < 64; depth++ {
		if _, pending := err.(interface{ FinishCleanup() error }); pending {
			return nil, false
		}
		if _, pending := err.(interface{ FinishCaller() error }); pending {
			return nil, false
		}
		if gap, ok := err.(*CurrentParticleModifierUpdateGap); ok {
			return gap, gap != nil && gap.record >= 0 && gap.kind != ""
		}
		switch e := err.(type) {
		case interface{ Unwrap() []error }:
			var only error
			for _, child := range e.Unwrap() {
				if child == nil {
					continue
				}
				if only != nil {
					return nil, false
				}
				only = child
			}
			err = only
		case interface{ Unwrap() error }:
			err = e.Unwrap()
		default:
			return nil, false
		}
	}
	return nil, false
}

func (a *CurrentAssets) certifyDetachedClonePreparation(cause error, file string, flags uint32, root CurrentAVReference, source *CurrentAsset) error {
	gap, ok := singleCurrentPreparationGap(cause)
	if !ok || flags != 0x24 || root.node == nil || root.node.parent >= 0 ||
		root.node.effectLifetime == nil || !root.node.effectLifetime.retired ||
		root.node.effectLifetime.references != 0 || source == nil ||
		a.cached[file] != source || source.root == nil || source.root.node == nil ||
		source.root.node == root.node || source.root.node.effectLifetime == nil {
		return cause
	}
	cache := source.root.node.effectLifetime
	if cache.retired || cache.terminal || cache.references == 0 {
		return cause
	}
	return &CurrentAssetPreparationRefusal{cause: cause, certified: true,
		info: CurrentAssetPreparationRefusalInfo{
			Path: file, Reference: source.Reference, Record: gap.record,
			Receiver: gap.kind, Operation: "ParticleModifier.v3C",
			Prefix: "SOURCE/cache retained; detached native clone Prepare refused; clone terminal completed; no acquisition output or destination attachment",
			Cause:  cause.Error(),
		}}
}
