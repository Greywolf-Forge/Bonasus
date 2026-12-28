// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentPublishedDrawObject struct {
	item CurrentDrawObject
	gate CurrentGeometryDrawBorrow
}

type currentDrawPublication struct {
	tree *CurrentTree
	root int
	rows []currentPublishedDrawObject
	tail error
}

func (s *CurrentTree) CloneDraw(root int, clock *InlineTimeCache, runtime CurrentRuntimeSnapshotFactory) (*CurrentTree, error) {
	if s == nil || s.observation {
		return nil, errors.New("CURRENT draw capture requires the live producer")
	}
	tree, err := s.Clone(clock, runtime)
	if err != nil {
		return nil, err
	}
	p := &currentDrawPublication{tree: tree, root: root}

	p.tail = s.VisitCurrentDrawObjects(root, func(item CurrentDrawObject) error {
		gate, err := borrowCurrentGeometryDraw(s.nodes[item.Object])
		if err != nil {
			return err
		}
		p.rows = append(p.rows, currentPublishedDrawObject{item, gate})
		return nil
	})
	tree.drawPublication = p
	return tree, nil
}

func (p *currentDrawPublication) visit(tree *CurrentTree, root int, visit func(CurrentDrawObject) error) error {
	if tree != p.tree || root != p.root || visit == nil {
		return errors.New("CURRENT draw snapshot changed its published tree, root or receiver")
	}
	for _, row := range p.rows {
		if err := row.gate.Admit(); err != nil {
			return err
		}
		if err := visit(row.item); err != nil {
			return err
		}
	}
	return p.tail
}

func (s *CurrentTree) IndexDrawGeometry(gates map[CurrentGeometryDrawBorrow]struct{}) {
	if p := s.drawPublication; p != nil {
		for _, row := range p.rows {
			gates[row.gate] = struct{}{}
		}
	}
}
