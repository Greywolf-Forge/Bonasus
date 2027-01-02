// SPDX-License-Identifier: MIT
package nap

import "slices"

func (s *CurrentTree) ReleaseRetired() {
	if s == nil || s.observation {
		return
	}
	keep := retiredClosure{tree: s, nodes: make(map[*plotCurrentAV]bool), imports: make(map[*CurrentImport]bool)}
	for _, node := range s.nodes {
		if node != nil && !releasableAV(node) {
			keep.node(node)
		}
	}
	for identity, state := range s.skins {
		if state != nil && state.current != nil && !state.current.snapshot && !state.current.retired {
			keep.skin(identity)
		}
	}
	for _, a := range s.actors {
		if a != nil && !a.retired {
			keep.actor(a)
		}
	}
	keep.finish()
	if keep.interrupted {
		return
	}

	s.actors = slices.DeleteFunc(s.actors, func(a *CurrentActor) bool { return !keep.actors[a] })

	for id, node := range s.nodes {
		if node != nil && !keep.nodes[node] {
			s.nodes[id] = nil
		}
	}
	end := len(s.nodes)
	for end > 0 && s.nodes[end-1] == nil {
		end--
	}
	s.nodes, s.sunNodes = s.nodes[:end], min(s.sunNodes, end)
	gone := func(origin *CurrentImport) bool {
		return origin != nil && origin.tree == s && len(origin.occurrences) != 0 && !keep.imports[origin]
	}
	s.attachments = slices.DeleteFunc(s.attachments, func(a CurrentAttachment) bool { return gone(a.Origin) })
	s.imports = slices.DeleteFunc(s.imports, gone)
	skins, shaders := make(map[*CurrentSkinInstance]bool), make(map[*CurrentGeometryShader]bool)
	for node := range keep.nodes {
		skins[node.skin], shaders[node.shader] = true, true
	}
	for identity, state := range s.skins {
		if !skins[identity] && (state == nil || state.current == nil || state.current.retired) {
			delete(s.skins, identity)
		}
	}
	for identity := range s.shaders {
		if !shaders[identity] {
			delete(s.shaders, identity)
		}
	}
}

func releasableAV(node *plotCurrentAV) bool {
	life := node.effectLifetime
	return life != nil && life.retired && !currentAVFxWidgetTerminalPending(life)
}

type retiredClosure struct {
	tree    *CurrentTree
	nodes   map[*plotCurrentAV]bool
	imports map[*CurrentImport]bool
	pending []*plotCurrentAV

	controllers retiredSet[currentTimeController]
	managers    retiredSet[currentActorManager]
	banks       retiredSet[currentControllerBank]
	actors      retiredSet[CurrentActor]
	sequences   retiredSet[currentActorSequence]
	interrupted bool
}

func (c *retiredClosure) node(node *plotCurrentAV) {
	if node != nil && !c.nodes[node] {
		c.nodes[node] = true
		c.pending = append(c.pending, node)
	}
}

func (c *retiredClosure) object(id int) {
	if id >= 0 && id < len(c.tree.nodes) {
		c.node(c.tree.nodes[id])
	}
}

func (c *retiredClosure) origin(origin *CurrentImport) {
	if origin == nil || c.imports[origin] {
		return
	}
	c.imports[origin] = true
	if origin.tree == c.tree {
		c.bank(origin.managed)
		for _, id := range origin.occurrences {
			c.object(id)
		}
	}
}

func (c *retiredClosure) skin(identity *CurrentSkinInstance) {
	if state := c.tree.skins[identity]; state != nil {
		c.origin(state.root.origin)
		for _, bone := range state.bones {
			c.origin(bone.origin)
		}
	}
}

func (c *retiredClosure) finish() {
	for len(c.pending) != 0 {
		node := c.pending[len(c.pending)-1]
		c.pending = c.pending[:len(c.pending)-1]
		c.origin(node.origin)
		c.origin(node.drawOrigin)
		c.object(node.parent)
		for _, id := range node.children {
			c.object(id)
		}
		for _, id := range node.effectExclusions {
			c.object(id)
		}
		c.object(node.replacement - 1)
		for _, target := range node.effectTargets {
			c.member(target)
		}
		for _, refs := range [][]CurrentEffectReference{node.effectLinks.references(), node.lightBinding.objects,
			node.lightBinding.projectedLights, node.lightBinding.projected, {node.environment.effect, node.lightBinding.fogMap}} {
			for _, ref := range refs {
				c.member(ref.node)
			}
		}
		if node.unitProperties != nil {
			for _, ref := range node.unitProperties.local {
				c.origin(ref.origin)
			}
			for slot := range unitPropertyCount {
				ref := node.unitProperties.reached(slot)
				c.origin(ref.origin)
			}
		}
		c.skin(node.skin)
		c.controller(node.controller)
	}
}

func (c *retiredClosure) member(node *plotCurrentAV) {
	if node == nil || c.nodes[node] {
		return
	}
	if slices.Contains(c.tree.nodes, node) {
		c.node(node)
	}
}
