// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentDirectionalFrameVersion struct {
	kind     DynamicEffectKind
	revision uint32
	words    [13]uint32
}

type currentDirectionalFrameProof struct {
	issuer        *EffectIssuer
	constructions uint32
	versions      map[EffectIdentity]currentDirectionalFrameVersion
}

func directionalFrameVersion(light CurrentBoundLight) currentDirectionalFrameVersion {
	value := currentDirectionalFrameVersion{kind: light.Kind, revision: light.State.Revision}
	value.words[0] = math.Float32bits(light.State.Value.Dimmer)
	at := 1
	for _, v := range [...]NIFVec3{light.State.Direction, light.State.Value.Ambient, light.State.Value.Diffuse, light.State.Value.Specular} {
		value.words[at], value.words[at+1], value.words[at+2] = math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z)
		at += 3
	}
	return value
}

func (d *CurrentLightDevice) ProjectDirectionalFrame(issuer *EffectIssuer, inputs []CurrentLightInput) ([]CurrentDirectionalProjection, error) {
	if err := d.valid(); err != nil {
		return nil, err
	}
	if d.sourceBound {
		return nil, unsupportedCurrent("CURRENT guarded projection requires a cold device without source Bind history")
	}
	count, err := issuer.ConstructedEffects()
	if err != nil {
		return nil, err
	}
	if count > 1024 {
		return nil, unsupportedCurrent("CURRENT guarded projection lacks its conservative process lifetime bound")
	}
	old := d.projectionProof
	if old != nil {
		if issuer != old.issuer {
			return nil, errors.New("CURRENT guarded projection changed its process issuer")
		}
		if count < old.constructions {
			return nil, errors.New("CURRENT guarded projection rewound its process constructor prefix")
		}
	}

	observed := make(map[EffectIdentity]currentDirectionalFrameVersion)
	for _, input := range inputs {
		for _, light := range input.Lights {
			if light.Identity.issuer != issuer || light.Identity.index <= 1 || uint32(light.Identity.index-1) > count {
				return nil, errors.New("CURRENT guarded projection light is outside its complete constructor prefix")
			}
			version := directionalFrameVersion(light)
			if old != nil {
				if prior, found := old.versions[light.Identity]; found {
					if version.kind != prior.kind {
						return nil, errors.New("CURRENT guarded projection changed a physical light kind")
					}
					if version.revision < prior.revision {
						return nil, unsupportedCurrent("CURRENT guarded projection encountered B8 rewind or wrap")
					}
					if version.kind == DynamicDirectionalLight && version.revision == prior.revision && version.words != prior.words {
						return nil, unsupportedCurrent("CURRENT guarded projection changed raw Directional words at equal B8")
					}
				}
			}
			observed[light.Identity] = version
		}
	}
	result, err := d.ProjectDirectionalBatch(inputs)
	if err != nil {
		return nil, err
	}

	count, err = issuer.ConstructedEffects()
	if err != nil {
		return nil, err
	}
	if count > 1024 {
		return nil, unsupportedCurrent("CURRENT guarded projection outgrew its conservative process lifetime bound")
	}
	if old == nil {
		old = &currentDirectionalFrameProof{issuer: issuer, versions: make(map[EffectIdentity]currentDirectionalFrameVersion)}
		d.projectionProof = old
	}
	old.constructions = count
	for id, version := range observed {
		old.versions[id] = version
	}
	return result, nil
}
