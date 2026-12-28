package nap

import (
	"errors"
	"strings"
)

func (p *Pose) HidePrivateCutTrees() error {
	return p.applyPrivateCuts(nil, nil)
}

func (p *Playback) HidePrivateCutTrees() error {
	if p == nil || p.Mesh == nil {
		return errors.New("private metadata has no playback pose")
	}
	return p.Mesh.applyPrivateCuts(p.nodes, nil)
}

func (p *Pose) applyPrivateCuts(nodes, embedded map[int]PoseNode) error {
	marked, err := p.hidePrivateCutTrees()
	if err != nil {
		return err
	}
	for _, id := range marked {
		for _, bank := range [...]map[int]PoseNode{nodes, embedded} {
			if n, ok := bank[id]; ok {
				n.Hidden = true
				bank[id] = n
			}
		}
	}
	return p.Apply(nodes)
}

func privateCutTreeText(text string) bool {
	text, _, _ = strings.Cut(text, "\x00")

	for _, token := range strings.FieldsFunc(text, func(c rune) bool {
		return c == ' ' || c == '\n' || c == '\r'
	}) {
		if len(token) >= 7 && avASCIIName(token[:7]) == "cuttree" {
			return true
		}
	}
	return false
}

func (p *Pose) hidePrivateCutTrees() ([]int, error) {
	if p == nil || p.rig == nil || p.rig.geometry == nil {
		return nil, errors.New("private metadata has no scene occurrence")
	}
	if p.current != nil {
		return nil, unsupportedCurrent("private metadata requires its owning CURRENT constructor")
	}
	records := p.rig.geometry.Walk.Records
	type visit struct {
		id   int
		post bool
	}
	stack := make([]visit, 0, len(p.rig.order)*2)
	roots := p.rig.geometry.Walk.Roots
	for i := len(roots) - 1; i >= 0; i-- {
		if roots[i].Value >= 0 {
			stack = append(stack, visit{id: int(roots[i].Value)})
		}
	}
	state := make(map[int]uint8)
	var marked []int
	for len(stack) != 0 {
		next := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if next.id < 0 || next.id >= len(records) || records[next.id].Local == nil {
			return marked, errors.New("private metadata reached an invalid AV")
		}
		record := &records[next.id]
		if !next.post {
			if state[next.id] == 1 {
				return marked, errors.New("private metadata reached a cyclic AV graph")
			}
			if state[next.id] == 2 {
				continue
			}
			state[next.id] = 1
			stack = append(stack, visit{id: next.id, post: true})
			for i := len(record.References) - 1; i >= 0; i-- {
				ref := record.References[i]
				if ref.Value >= 0 && strings.HasPrefix(ref.Role, "child[") {
					stack = append(stack, visit{id: int(ref.Value)})
				}
			}
			continue
		}
		match := false
		for _, ref := range record.References {
			if ref.Value < 0 || !strings.HasPrefix(ref.Role, "extra[") {
				continue
			}
			if int(ref.Value) >= len(records) {
				return marked, errors.New("private metadata reached an invalid extra")
			}
			extra := &records[ref.Value]
			if extra.Type == "NiStringExtraData" && privateCutTreeText(extra.ExtraString) {
				match = true
			}
		}
		if match {
			if p.plotCutHidden == nil {
				p.plotCutHidden = make(map[int]bool)
			}
			p.plotCutHidden[next.id] = true
			marked = append(marked, next.id)
		}
		state[next.id] = 2
	}
	return marked, nil
}
