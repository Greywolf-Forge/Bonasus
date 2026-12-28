// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *currentActorManager) trackTarget(clip *Clip, track *trackBinding) (int, error) {
	if track == nil {
		return -1, errors.New("managed CURRENT target has no source descriptor")
	}
	name := track.targetName
	if track.lookAt == nil {
		records := clip.rig.geometry.Walk.Records
		if track.node < 0 || track.node >= len(records) {
			return -1, errors.New("managed CURRENT target has no source owner")
		}
		name = records[track.node].Name
	}
	target := a.origin.tree.Find(a.master, name)
	if target >= 0 {
		node := a.origin.tree.nodes[target]
		if node.origin != a.origin || node.replaced {
			return -1, errors.New("managed CURRENT palette crossed an import")
		}
	}
	return target, nil
}

func (a *currentActorManager) bindMultiTargets(clip *Clip, multi *currentManagedController) (map[int]currentSequenceBinding, error) {
	out := make(map[int]currentSequenceBinding)
	if multi == nil {
		return out, nil
	}
	for index := range clip.bindings {
		track := &clip.bindings[index]
		if track.controllerKind != "NiTransformController" {
			continue
		}
		target, err := a.trackTarget(clip, track)
		if err != nil {
			return out, err
		}
		if target < 0 {
			continue
		}
		slot := -1
		for j, v := range multi.targets {
			if v.object == target {
				slot = j
				break
			}
		}
		if slot < 0 {
			for j, v := range multi.targets {
				if v.object < 0 {
					slot = j
					break
				}
			}
		}
		if slot < 0 {
			continue
		}
		out[index] = a.ensureTarget(multi, slot, target, track)
		source := a.origin.tree.nodes[target].source
		chain, err := a.controllerChain(source)
		if err != nil {
			return out, err
		}
		for _, id := range chain {
			if a.controllerKind(id) == "NiTransformController" {
				a.detachController(source, id)
				break
			}
		}
	}
	return out, nil
}
