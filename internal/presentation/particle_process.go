// SPDX-License-Identifier: MIT
package presentation

import (
	"sync"
	"sync/atomic"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

type ParticleGlobals struct {
	Pi, TwoPi                float32
	ConstructorOrigin        [3]float32
	MeshConstructorDirection [3]float32
}

type ParticleProcess struct {
	pathBankMu              sync.Mutex
	pathBankFlags           uint32
	pathBankScale           float32
	planarMu                sync.Mutex
	planarGlobals           planarColliderGlobals
	meshNormalTable         [256]uint32
	meshStrips              *meshStripsCache
	geometryIssuer          *nap.EffectIssuer
	random                  *graphicscrt.Stream
	globals                 atomic.Pointer[ParticleGlobals]
	rotationMu              sync.Mutex
	rotationFlags           uint32
	rotationThreshold       float32
	legacyRotationMu        sync.Mutex
	legacyRotationFlags     uint32
	legacyRotationThreshold float32
}

func NewParticleProcess(random *graphicscrt.Stream) *ParticleProcess {
	pi, twoPi := particlemath.StartupAngles()
	p := &ParticleProcess{random: random, meshNormalTable: newMeshNormalTable(), meshStrips: newMeshStripsCache()}

	p.StoreGlobals(ParticleGlobals{Pi: pi, TwoPi: twoPi, MeshConstructorDirection: [3]float32{1, 0, 0}})
	return p
}

func (p *ParticleProcess) Random() *graphicscrt.Stream {
	if p == nil {
		return nil
	}
	return p.random
}

func (p *ParticleProcess) Globals() (ParticleGlobals, bool) {
	if p == nil {
		return ParticleGlobals{}, false
	}
	g := p.globals.Load()
	if g == nil {
		return ParticleGlobals{}, false
	}
	return *g, true
}

func (p *ParticleProcess) StoreGlobals(g ParticleGlobals) { p.globals.Store(&g) }
