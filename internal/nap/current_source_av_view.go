// SPDX-License-Identifier: MIT
package nap

import "errors"

func (v CurrentSourceView) AVForRecord(record int) (CurrentAVReference, error) {
	if v.stream == nil || v.stream.closed || record < 0 || record >= len(v.stream.records) {
		return CurrentAVReference{}, errors.New("AV lookup requires its active SOURCE table")
	}
	ref := CurrentAVReference{node: v.stream.records[record].av}
	if err := ref.live(); err != nil {
		return CurrentAVReference{}, err
	}
	return ref, nil
}
