//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/nap"
)

type actorView struct {
	container nodeRef
	clip      *nap.Clip
	textures  []SceneTexture
	pending   []string
}

func (v *actorView) remember(r *SceneReport, textures, pending int) {
	v.textures = slices.Clone(r.Textures[textures:])
	v.pending = slices.Clone(r.PendingGraphics[pending:])
}

type transferKind uint8

const (
	transferPanel transferKind = iota
	transferButtonSkin
	transferTableCaption
	transferPortraitTarget
	transferActorNode
)

type subtreeTransfer struct {
	container, from, to nodeRef
	source, destination *spatialFigure
	oldIndex            int
	kind                transferKind
}

func (s *scene) transferActor(v actorView, from, to nodeRef, source, dest *spatialFigure, r *SceneReport) {
	s.tree.transfers = append(s.tree.transfers, subtreeTransfer{container: v.container, from: from, to: to, source: source, destination: dest})
	r.Textures = append(r.Textures, v.textures...)
	r.PendingGraphics = append(r.PendingGraphics, v.pending...)
}

func (t *DialogTree) RetainedActors() int        { return t.report.RetainedActors }
func (t *DialogTree) RetainedPortraitViews() int { return t.report.RetainedPortraitViews }

func (s *scene) finishTransfers() error {
	moves := s.tree.transfers

	ids := make([][3]uint64, len(moves))
	for i, m := range moves {
		for j, node := range []nodeRef{m.container, m.from, m.to} {
			if node == nil {
				return errors.New("subtree transfer has a missing physical owner")
			}
			id := s.integer(node, "get_instance_id")
			if s.err != nil {
				return s.err
			}
			if id <= 0 {
				return errors.New("subtree transfer has no ObjectDB identity")
			}
			ids[i][j] = uint64(id)
		}
		if s.nodeParent(m.container) != m.from {
			return errors.Join(s.err, fmt.Errorf("subtree transfer %d changed its source parent", i))
		}
	}
	resolve := func(i int) (nodeRef, nodeRef, nodeRef, error) {
		read := scene{w: s.w}
		var nodes [3]nodeRef
		for j, id := range ids[i] {
			nodes[j] = read.objectByID(id)
			if read.err != nil {
				return nil, nil, nil, read.err
			}
			if nodes[j] == nil {
				return nil, nil, nil, fmt.Errorf("subtree transfer %d owner %d was retired", i, id)
			}
		}
		return nodes[0], nodes[1], nodes[2], nil
	}
	parentIs := func(i int, destination bool) error {
		node, from, to, err := resolve(i)
		if err != nil {
			return err
		}
		want := from
		if destination {
			want = to
		}
		read := scene{w: s.w}
		parent := read.nodeParent(node)
		if read.err != nil {
			return read.err
		}
		if parent != want {
			return fmt.Errorf("subtree transfer %d did not retain its physical parent", i)
		}
		return nil
	}
	moved := 0
	for i := range moves {
		m := &moves[i]
		node, _, to, err := resolve(i)
		if err != nil {
			s.err = err
			break
		}
		if err = parentIs(i, false); err != nil {
			s.err = err
			break
		}
		m.oldIndex = s.integer(node, "get_index")
		if s.err != nil {
			break
		}
		s.set(node, "reparent", to, false)

		moved = i + 1
		s.err = errors.Join(s.err, parentIs(i, true))
		if s.err != nil {
			break
		}
		node, _, to, err = resolve(i)
		if err != nil {
			s.err = err
			break
		}
		s.set(to, "move_child", node, 0)
		if s.err != nil {
			break
		}
	}
	if s.err == nil {
		for i := range moves {
			if err := parentIs(i, true); err != nil {
				s.err = err
				break
			}
		}
	}
	if s.err != nil {
		var rollback error
		for i := moved - 1; i >= 0; i-- {
			node, from, to, err := resolve(i)
			if err != nil {
				rollback = errors.Join(rollback, err)
				continue
			}
			undo := scene{w: s.w}
			parent := undo.nodeParent(node)
			if undo.err != nil {
				rollback = errors.Join(rollback, undo.err)
				continue
			}
			if parent == from {
				continue
			}
			if parent != to {
				rollback = errors.Join(rollback, fmt.Errorf("subtree transfer %d left both rollback mounts", i))
				continue
			}
			undo.set(node, "reparent", from, false)
			readback := parentIs(i, false)
			rollback = errors.Join(rollback, undo.err, readback)
			if undo.err != nil || readback != nil {
				continue
			}
			node, from, _, err = resolve(i)
			if err != nil {
				rollback = errors.Join(rollback, err)
				continue
			}
			undo.set(from, "move_child", node, moves[i].oldIndex)
			rollback = errors.Join(rollback, undo.err, parentIs(i, false))
		}
		return errors.Join(s.err, rollback)
	}
	for _, m := range moves {
		if m.source != nil {
			*m.destination = *m.source
			*m.source = spatialFigure{}
			s.tree.report.RetainedActors++
			continue
		}
		switch m.kind {
		case transferButtonSkin:
			s.tree.report.RetainedButtonSkins++
		case transferTableCaption:
			s.tree.report.RetainedTableCaptions++
		case transferPanel:
			s.tree.report.RetainedPanels++
		case transferPortraitTarget:
			s.tree.report.RetainedPortraitViews++
		}
	}
	s.tree.transfers = nil
	return nil
}
