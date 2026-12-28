// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"sync"
)

type CurrentParticleDataReference struct{ object *currentParticleDataLifetime }
type currentParticleDataLifetime struct {
	streamID          uint16
	streamIDKnown     bool
	issuer            *EffectIssuer
	assets            *CurrentAssets
	rendererMu        sync.Mutex
	rendererData      GeometryResident
	consistency       uint16
	maximum           uint16
	rendererClosed    bool
	kind              string
	references        uint32
	terminal, retired bool
	members           CurrentParticleDataMembers
}

type CurrentParticleDataMembers interface{ ReleaseParticleDataMembers() error }

func newCurrentParticleData(kind string, issuer *EffectIssuer, assets *CurrentAssets) (CurrentParticleDataReference, error) {
	if issuer != nil && !issuer.geometryDataIDReady {
		return CurrentParticleDataReference{}, unsupportedCurrent("ParticleData requires an initialized construction process")
	}
	if kind != "NiPSysData" && kind != "NiMeshPSysData" {
		return CurrentParticleDataReference{}, unsupportedCurrent("particle Data constructor %s is not qualified", kind)
	}
	p := &currentParticleDataLifetime{kind: kind, issuer: issuer, assets: assets}

	if issuer != nil {
		p.streamID, p.streamIDKnown = issuer.issueGeometryDataID(), true
	}
	p.consistency = 0x8000
	return CurrentParticleDataReference{p}, nil
}

func ConstructNativeParticleData(kind string, source ...CurrentParticleDataReference) (CurrentParticleDataReference, error) {
	var issuer *EffectIssuer
	var assets *CurrentAssets
	if len(source) != 0 {
		s := source[0].object
		if s == nil || s.terminal || s.issuer == nil || !s.streamIDKnown {
			return CurrentParticleDataReference{}, errors.New("native ParticleData constructor lacks its live source process")
		}
		issuer, assets = s.issuer, s.assets
	}

	return newCurrentParticleData(kind, issuer, assets)
}
func (r CurrentParticleDataReference) IsNull() bool { return r.object == nil }
func (r CurrentParticleDataReference) Type() string {
	if r.object == nil {
		return ""
	}
	return r.object.kind
}
func (r CurrentParticleDataReference) ReferenceCount() (uint32, error) {
	if r.object == nil {
		return 0, unsupportedCurrent("ParticleData lacks an actual constructor")
	}
	return r.object.references, nil
}
func (r CurrentParticleDataReference) BindMembers(members CurrentParticleDataMembers) error {
	if r.object == nil || members == nil || r.object.terminal || r.object.members != nil {
		return errors.New("ParticleData payload requires one live factory allocation")
	}
	r.object.members = members
	return nil
}
func (r CurrentParticleDataReference) Members() (CurrentParticleDataMembers, error) {
	if r.object == nil || r.object.terminal || r.object.members == nil {
		return nil, errors.New("ParticleData has no live bound payload")
	}
	return r.object.members, nil
}
func (r CurrentParticleDataReference) Retain() error {
	p := r.object
	if p == nil || p.terminal || p.retired || p.references == math.MaxUint32 {
		return unsupportedCurrent("ParticleData cannot retain its current physical state")
	}
	p.references++
	return nil
}
func (r CurrentParticleDataReference) Release() error {
	p := r.object
	if p == nil {
		return unsupportedCurrent("ParticleData has no physical lifetime")
	}
	if p.retired {
		return nil
	}
	if !p.terminal {
		if p.references == 0 {
			return errors.New("ParticleData has no releasable reference")
		}
		p.references--
		if p.references != 0 {
			return nil
		}
		p.terminal = true
	}
	if p.members != nil {
		if err := p.members.ReleaseParticleDataMembers(); err != nil {
			return err
		}
	} else if err := r.RetireGeometryRenderer(); err != nil {
		return err
	}
	p.retired = true
	return nil
}
func (v CurrentSourceView) ParticleDataReference(record int) (CurrentParticleDataReference, error) {
	if v.stream == nil || v.stream.closed || record < 0 || record >= len(v.stream.records) {
		return CurrentParticleDataReference{}, errors.New("ParticleData lookup requires its active SOURCE table")
	}
	r := v.stream.records[record].particleData
	if r.IsNull() || r.object.terminal {
		return CurrentParticleDataReference{}, fmt.Errorf("SOURCE record%d has no live typed ParticleData constructor", record)
	}
	return r, nil
}

type CurrentParticleDataSlot struct{ value CurrentParticleDataReference }

func (s *CurrentParticleDataSlot) Borrow() CurrentParticleDataReference { return s.value }
func (s *CurrentParticleDataSlot) Set(value CurrentParticleDataReference, allowNull bool) error {
	if s == nil {
		return errors.New("ParticleData assignment lacks its physical B4 slot")
	}
	if value.IsNull() && !allowNull || s.value == value {
		return nil
	}
	if !s.value.IsNull() {
		if err := s.value.Release(); err != nil {
			return err
		}
	}
	s.value = value
	if !value.IsNull() {
		return value.Retain()
	}
	return nil
}
func (s *CurrentParticleDataSlot) Clear() error { return s.Set(CurrentParticleDataReference{}, true) }

type ParticleDataRetirementBackend interface {
	RetireParticleData(CurrentParticleDataReference) error
}

func (p *EffectIssuer) SetParticleDataRetirement(retire func(CurrentParticleDataReference) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.particleDataRetirement = retire
	p.profileMu.Unlock()
}

func (r CurrentParticleDataReference) CheckRendererRetirement() error {
	p := r.object
	if p == nil {
		return unsupportedCurrent("ParticleData renderer retirement has no physical constructor")
	}
	if !p.terminal || p.retired || p.references != 0 {
		return unsupportedCurrent("ParticleData renderer retirement requires its pending terminal owner (references=%d)", p.references)
	}
	return nil
}

func (r CurrentParticleDataReference) RetireGeometryRenderer() error {
	if err := r.CheckRendererRetirement(); err != nil {
		return err
	}
	p := r.object
	if p.assets != nil && p.assets.geometry != nil {
		if renderer, ok := p.assets.geometry.(ParticleDataRetirementBackend); ok {
			return r.finishRendererRetirement(renderer.RetireParticleData(r))
		}
	}
	if p.issuer != nil {
		p.issuer.profileMu.RLock()
		callback := p.issuer.particleDataRetirement
		p.issuer.profileMu.RUnlock()
		if callback != nil {
			return r.finishRendererRetirement(callback(r))
		}
	}
	return unsupportedCurrent("ParticleData terminal requires the actual GeometryData renderer+9C receiver")
}
func RetireUnresidentParticleData(r CurrentParticleDataReference) error {
	if err := r.CheckRendererRetirement(); err != nil {
		return err
	}
	resident, err := r.RendererDataForRetirement()
	if err != nil {
		return err
	}
	if resident != nil {
		return unsupportedCurrent("ParticleData has a warm renderer descriptor")
	}
	return nil
}
