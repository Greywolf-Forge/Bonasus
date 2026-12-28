// SPDX-License-Identifier: MIT
package nap

func (p *InlinePlayback) CloneNativeRuntimeControls() (*InlinePlayback, error) {
	if p == nil {
		return nil, nil
	}
	if p.source == nil {
		return nil, unsupportedCurrent("native runtime controls lack their physical inline source")
	}
	owners := make(map[int32]bool)
	for _, channel := range p.source.channels {
		owner := channel.property
		if channel.node >= 0 {
			owner = int32(channel.node)
		}
		owners[owner] = true
	}
	for owner := range p.source.materials {
		owners[owner] = true
	}
	for owner := range p.source.textures {
		owners[owner] = true
	}
	return cloneNativeInline(p, owners, nil)
}
