// SPDX-License-Identifier: MIT
package nap

func (r CurrentKFMReference) CurrentModelResource() (string, bool, error) {
	p := r.tool
	if p == nil || p.life.snapshot || p.life.terminal || !p.loaded {
		return "", false, unsupportedCurrent("KFM model resource query requires a completed live physical Tool")
	}
	if p.resourceQuery != nil {
		return "", false, unsupportedCurrent("KFM resource query is stopped at %s", p.resourceQuery.phase)
	}
	if !p.model.present {
		return "", false, nil
	}
	if p.model.released {
		return "", false, unsupportedCurrent("KFM model resource query reached a released model name")
	}
	return p.currentResource(sourceCString(p.model.value), nil, false)
}
