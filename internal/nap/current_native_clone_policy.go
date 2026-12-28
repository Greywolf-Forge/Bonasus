// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

type currentNativeClonePolicy struct {
	hostInitialization currentHostControllerInitialization
	mode               uint32
	suffix             byte
	known              bool
}

func (p *EffectIssuer) InitializeGameClonePolicy() error {
	if p == nil {
		return errors.New("native clone policy has no process owner")
	}
	p.profileMu.Lock()
	p.clonePolicy = currentNativeClonePolicy{mode: 1, suffix: 0x24, known: true}
	p.profileMu.Unlock()
	return nil
}
func (p *EffectIssuer) nativeClonePolicy() currentNativeClonePolicy {
	if p == nil {
		return currentNativeClonePolicy{suffix: 0x24}
	}
	p.profileMu.RLock()
	value := p.clonePolicy
	value.hostInitialization = p.hostControllerInitialization
	p.profileMu.RUnlock()
	return value
}
func (p currentNativeClonePolicy) name(source string, present bool) (string, bool, error) {
	if !present {

		return "", false, nil
	}
	if !p.known {
		return "", false, unsupportedCurrent("native ObjectNET non-NULL name requires actual process clone policy")
	}
	switch p.mode {
	case 1:
		return sourceCString(source), true, nil
	case 2:
		return strings.Clone(sourceCString(source)) + string([]byte{p.suffix}), true, nil
	default:
		return "", false, nil
	}
}
