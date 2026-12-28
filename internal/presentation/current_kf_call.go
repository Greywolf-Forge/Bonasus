// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type CurrentKFCallObservation struct {
	SequenceID     uint16
	Requested      string
	AcquireFlags   uint32
	Reference      nap.AssetRef
	Stage          string
	SourcePresent  bool
	AdoptionCalled bool
	Adopted        bool
	RegisterEvents bool
	Completed      bool
	Error          string
}

func (v *CurrentAnimationWrapper) SetKFCallObserver(observe func(CurrentKFCallObservation)) {
	v.observeKFCall = observe
}
