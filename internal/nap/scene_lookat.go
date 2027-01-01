// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *InlinePlayback) sampleSceneLookAt(c *inlineChannel, at float32) error {
	input := p.lookAts[c.clock.Interpolator]
	if input == nil || input.physical != nil {
		return errors.New("scene LookAt has no input of its own")
	}
	var parent *NIFTransformRaw
	if id := p.source.rig.graph[c.node].parent; id >= 0 {
		world, err := p.sceneWorld(id)
		if err != nil {
			return err
		}
		parent = &world
	}
	var aim *NIFVec3
	if id := input.source.Target; id >= 0 {
		world, err := p.sceneWorld(int(id))
		if err != nil {
			return err
		}
		aim = &world.Translation
	}
	node, err := p.sceneNode(c.node)
	if err != nil {
		return err
	}
	var pose KFTransform
	valid, err := input.sampleWithInputs(at, node.Local.Translation, parent, aim, &pose,
		currentLookAtInputs{point: p.sampleLookAtPoint, scalar: p.sampleLookAtScalar})
	if err != nil || !valid {
		return err
	}
	write := trackBinding{pose: &pose}
	if err := write.applyTransform(&node, at, directChannel); err != nil {
		return err
	}
	p.nodes[c.node] = node
	return nil
}

func (p *InlinePlayback) sceneNode(id int) (PoseNode, error) {
	if node, ok := p.nodes[id]; ok {
		return node, nil
	}
	record := &p.source.rig.geometry.Walk.Records[id]
	if record.Local == nil {
		return PoseNode{}, unsupportedCurrent("scene LookAt needs a node, not %s #%d", record.Type, id)
	}
	return PoseNode{Local: *record.Local, Hidden: record.Flags&1 != 0}, nil
}

func (p *InlinePlayback) sceneWorld(id int) (NIFTransformRaw, error) {
	node, err := p.sceneNode(id)
	if err != nil {
		return NIFTransformRaw{}, err
	}
	world := cityTRS(&node.Local)
	for at := p.source.rig.graph[id].parent; at >= 0; at = p.source.rig.graph[at].parent {
		if node, err = p.sceneNode(at); err != nil {
			return NIFTransformRaw{}, err
		}
		world = composeCurrentBillboardWorld(cityTRS(&node.Local), world)
	}
	return rawPlotTransform(world), nil
}
