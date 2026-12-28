// SPDX-License-Identifier: MIT
package nap

func (r CurrentKFMReference) ModelName() (string, bool, error) {
	p := r.tool
	if err := p.readable(); err != nil {
		return "", false, err
	}
	if p.model.released {
		return "", false, unsupportedCurrent("KFM model name owner was released")
	}
	return p.model.value, p.model.present, nil
}
