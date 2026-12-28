// SPDX-License-Identifier: MIT
package nap

func (r *nifRecordReader) readDynamicEffect() (bool, error) {
	if err := r.readNiAVObject(); err != nil {
		return false, err
	}
	enabled := true
	var err error
	if r.version >= 0x0a01006a {
		if enabled, err = r.readBool("dynamic effect switch"); err != nil {
			return false, err
		}
	}
	if r.version >= 0x0a010000 {
		if err = r.readRefList32("affected-node"); err != nil {
			return false, err
		}
	}
	return enabled, nil
}
