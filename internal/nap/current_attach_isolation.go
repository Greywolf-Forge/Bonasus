// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentAttachPreparationRefusal struct {
	Tree         *CurrentTree
	Body, Target int
	Token        string
	Info         CurrentAttachInfo
	Preparation  CurrentAssetPreparationRefusalInfo
}

type currentAttachPreparationBoundary struct {
	body, target                *plotCurrentAV
	bodyParent, targetParent    int
	nodes, imports, attachments int
}

func (s *CurrentTree) captureAttachPreparationBoundary(body, target int) currentAttachPreparationBoundary {
	if !s.valid(body) || !s.valid(target) {
		return currentAttachPreparationBoundary{}
	}
	b := currentAttachPreparationBoundary{
		body: s.nodes[body], target: s.nodes[target],
		bodyParent: s.nodes[body].parent, targetParent: s.nodes[target].parent,
		nodes: len(s.nodes), imports: len(s.imports), attachments: len(s.attachments),
	}
	if !s.matchesAttachPreparationBoundary(b, body, target) {
		return currentAttachPreparationBoundary{}
	}
	return b
}

func (s *CurrentTree) matchesAttachPreparationBoundary(b currentAttachPreparationBoundary, body, target int) bool {
	if !s.valid(body) || !s.valid(target) || b.body == nil || b.target == nil ||
		s.nodes[body] != b.body || s.nodes[target] != b.target ||
		b.body.parent != b.bodyParent || b.target.parent != b.targetParent ||
		len(s.nodes) != b.nodes || len(s.imports) != b.imports || len(s.attachments) != b.attachments {
		return false
	}
	for _, n := range []*plotCurrentAV{b.body, b.target} {
		life := n.effectLifetime
		if n.replaced || n.effectSnapshot || life == nil || life.retired || life.terminal || life.references == 0 {
			return false
		}
	}
	return true
}

func (s *CurrentTree) isolateAttachPreparation(b currentAttachPreparationBoundary, body int, token string, out CurrentAttachment, cause error, observe func(CurrentAttachPreparationRefusal) (bool, error)) (bool, error) {
	info, allowed := CurrentAssetPreparationIsolation(cause)
	if !allowed || info.Path != out.Info.Path || out.Root != -1 ||
		!s.matchesAttachPreparationBoundary(b, body, out.Target) {
		return false, nil
	}
	omit, err := observe(CurrentAttachPreparationRefusal{
		Tree: s, Body: body, Target: out.Target, Token: token, Info: out.Info, Preparation: info,
	})
	if err != nil || !omit {
		return false, err
	}
	if !s.matchesAttachPreparationBoundary(b, body, out.Target) {
		return false, errors.New("ATTACH diagnostic observation changed its entered physical owner")
	}

	return true, nil
}
