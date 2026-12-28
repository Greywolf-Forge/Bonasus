// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/nap"
)

func copyNativeParticleData(source *ParticleData) (ParticleData, error) {
	if source == nil || source.Source == nil {
		return ParticleData{}, errors.New("native NiPSysData copy lacks its physical source")
	}
	if source.Source.Old != nil {
		return ParticleData{}, errors.New("native particle Data requires its reached typed mesh/legacy copier")
	}
	kind := "NiPSysData"
	if source.mesh != nil {
		kind = "NiMeshPSysData"
	}
	ref, err := nap.ConstructNativeParticleData(kind, source.current)
	if err != nil {
		return ParticleData{}, err
	}
	maximum, err := source.current.Maximum()
	if err != nil {
		return ParticleData{}, err
	}
	n := int(maximum)
	if len(source.Positions) != n || len(source.Radii) != n || len(source.Sizes) != n {
		return ParticleData{}, errors.New("native NiPSysData copy reaches missing mandatory capacity arrays")
	}
	for _, size := range []int{len(source.Normals), len(source.Colors), len(source.Rotations),
		len(source.Angles), len(source.Axes), len(source.Descriptions), len(source.RotationSpeeds)} {
		if size != 0 && size != n {
			return ParticleData{}, fmt.Errorf("native NiPSysData capacity %d has a partial array of %d", n, size)
		}
	}

	positions := slices.Clone(source.Positions)
	normals := slices.Clone(source.Normals)
	colors := slices.Clone(source.Colors)
	if err := ref.CopyNativeMaximum(source.current); err != nil {
		return ParticleData{}, err
	}

	result := ParticleData{
		current:   ref,
		Source:    source.Source,
		Positions: positions,
		Normals:   normals,
		Colors:    colors,
		NIFParticleArrays: nap.NIFParticleArrays{
			Rotations:      slices.Clone(source.Rotations),
			Sizes:          slices.Clone(source.Sizes),
			Radii:          slices.Clone(source.Radii),
			Angles:         slices.Clone(source.Angles),
			Axes:           slices.Clone(source.Axes),
			Descriptions:   slices.Clone(source.Descriptions),
			RotationSpeeds: slices.Clone(source.RotationSpeeds),
		},
		Active: source.Active, Added: source.Added, Base: source.Base,
		Bound: source.Bound,
	}
	if source.mesh != nil {

		result.mesh = &particleMeshDataCurrent{fill: source.mesh.fill, fillKnown: source.mesh.fillKnown, pools: meshPointerArray[*particleMeshPool]{grow: 1}}
	}
	if err := result.bindPhysicalPayload(); err != nil {
		return result, err
	}
	return result, nil
}
