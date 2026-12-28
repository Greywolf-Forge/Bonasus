// SPDX-License-Identifier: MIT
package nap

type CurrentParticleModifierLookup interface {
	LookupCurrentParticleModifier(systemOccurrence int, name string) (sourceRecord int32, found bool, err error)
}

type CurrentParticleModifierNameLookup interface {
	LookupCurrentParticleModifierName(systemOccurrence int, readName func() (string, error)) (sourceRecord int32, found bool, err error)
}

type CurrentNativeParticleModifierLookup interface {
	NativeParticleModifierCopy(source CurrentParticleModifierLookup, record int32) (copiedRecord int32, found bool, err error)
}
