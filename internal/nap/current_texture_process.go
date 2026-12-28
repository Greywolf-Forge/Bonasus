// SPDX-License-Identifier: MIT
package nap

type currentTextureProcessLinks struct {
	processIssuer                *EffectIssuer
	processPrevious, processNext CurrentTextureReference
	processRegistered            bool
}

func (r CurrentTextureReference) processLinks() *currentTextureProcessLinks {
	if r.source != nil {
		return &r.source.currentTextureProcessLinks
	}
	if r.rendered != nil {
		return &r.rendered.currentTextureProcessLinks
	}
	if r.direct != nil {
		return &r.direct.currentTextureProcessLinks
	}
	return nil
}

func (p *EffectIssuer) registerCurrentTexture(r CurrentTextureReference) {
	p.textureMu.Lock()
	defer p.textureMu.Unlock()
	link := r.processLinks()
	link.processIssuer = p
	link.processPrevious, link.processNext = p.textureTail, CurrentTextureReference{}
	if !p.textureTail.IsNull() {
		p.textureTail.processLinks().processNext = r
	} else {
		p.textureHead = r
	}
	p.textureTail = r
	link.processRegistered = true
}

func (r CurrentTextureReference) unregisterProcess() {
	link := r.processLinks()
	if link == nil || !link.processRegistered {
		return
	}
	p := link.processIssuer
	p.textureMu.Lock()
	defer p.textureMu.Unlock()
	if p.textureHead == r {
		p.textureHead = link.processNext
	}
	if p.textureTail == r {
		p.textureTail = link.processPrevious
	}
	if !link.processPrevious.IsNull() {
		link.processPrevious.processLinks().processNext = link.processNext
	}
	if !link.processNext.IsNull() {
		link.processNext.processLinks().processPrevious = link.processPrevious
	}
	link.processRegistered = false
}
