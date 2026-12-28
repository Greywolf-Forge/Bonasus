// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
)

func (s *PlotMetadata) HasGeometry() bool { return s != nil && len(s.contours) != 0 }
func (s *PlotMetadata) HasNodes() bool    { return s != nil && len(s.aligned) != 0 }

const (
	plotRegistered uint8 = iota + 1
	plotGeometryPrepared
	plotGeometryDone
	plotNodesWritten
	plotContoursDone
	plotActorDone
)

func (s *PlotMetadata) BeginGeometry(bodyHasStore bool) error {
	if !s.validMetadataTree() || s.phase != plotRegistered {
		return errors.New("Plot geometry phase requires complete metadata registration")
	}
	if bodyHasStore {
		if e := s.Update(s.root, CurrentUpdate{VisitHidden: true, Controllers: false}); e != nil {
			return e
		}
	}
	s.phase = plotGeometryPrepared
	return nil
}

func (s *PlotMetadata) DeformGeometry(deform func(*PlotContourGeometry, lsystem.DefinitionTransform) error) error {
	if !s.validMetadataTree() || s.phase != plotGeometryPrepared || s.deform.active {
		return errors.New("Plot deformation requires the enclosing BODY update")
	}
	if len(s.contours) != 0 {
		if deform == nil {
			return errors.New("missing Plot contour deformation receiver")
		}
		for index := range s.contours {
			if e := s.deformCurrentContour(index, deform); e != nil {
				return e
			}
		}
	}
	s.bounds.AfterGeometry = s.nodes[s.root].bound
	s.phase = plotGeometryDone
	return nil
}

func (s *PlotMetadata) AlignNodes(sample CurrentTerrainSample) error {
	if !s.validMetadataTree() || s.phase != plotGeometryDone {
		return errors.New("Plot node phase requires the geometry phase")
	}
	if err := s.alignCurrent(s.CurrentTree, sample); err != nil {
		return err
	}
	s.phase = plotNodesWritten
	return nil
}

func (s *PlotMetadata) FinishNodes(bodyHasStore bool) error {
	if !s.validMetadataTree() || s.phase != plotNodesWritten {
		return errors.New("Plot node update requires all alignment rows")
	}
	if bodyHasStore {
		if e := s.Update(s.root, CurrentUpdate{VisitHidden: true, Controllers: false}); e != nil {
			return e
		}
	}
	s.bounds.BeforeActor = s.nodes[s.root].bound
	s.phase = plotContoursDone
	return nil
}

func (s *PlotMetadata) ResetActor(clip *Clip) (string, error) {
	if !s.validMetadataTree() || s.phase != plotContoursDone {
		return "", errors.New("Plot actor phase requires completed contour phases")
	}
	if clip != nil {
		if clip.rig != s.source {
			return "", errors.New("foreign Plot actor source")
		}
		if len(clip.emitters) != 0 {
			return "Plot actor requires live particle CURRENT", nil
		}
		t, e := clip.sequence.localTime(0)
		if e != nil {
			return "", e
		}
		for _, track := range clip.bindings {
			if track.node < 0 || track.node >= len(s.nodes) || s.nodes[track.node] == nil {
				return "", fmt.Errorf("missing Plot actor target %d", track.node)
			}
			n := s.nodes[track.node]
			value := PoseNode{Local: rawPlotTransform(n.local), Hidden: n.flags&1 != 0}
			visibility, e := track.sampleNode(&value, t)
			if e != nil {
				return "", e
			}
			n.local = cityTRS(&value.Local)
			if visibility {
				n.flags &^= 1
				if value.Hidden {
					n.flags |= 1
				}
			}
		}
	}
	if e := s.update(s.root, true); e != nil {
		return "", e
	}
	s.bounds.Full = s.nodes[s.root].bound
	s.phase = plotActorDone
	return "", nil
}

func (s *PlotMetadata) CurrentBounds() (PlotCurrentBounds, error) {
	if s == nil || s.phase != plotActorDone {
		return PlotCurrentBounds{}, errors.New("Plot CURRENT has unfinished phases")
	}
	return s.bounds, nil
}

func (s *PlotMetadata) ContourBounds() (PlotCurrentBounds, error) {
	if s == nil || s.phase != plotContoursDone {
		return PlotCurrentBounds{}, errors.New("Plot notification requires completed contour phases")
	}
	return s.bounds, nil
}

func rawPlotTransform(t lsystem.DefinitionTransform) NIFTransformRaw {
	return NIFTransformRaw{Rotation: NIFMatrix3Raw(t.Rotation), Translation: NIFVec3{t.Translation[0], t.Translation[1], t.Translation[2]}, Scale: t.Scale}
}

func (s *PlotMetadata) alignCurrent(tree *CurrentTree, sample CurrentTerrainSample) error {

	for index := 0; index < len(s.aligned); index++ {
		row := s.aligned[index]
		if err := tree.AlignToTerrain(row.object, row.followNormal, row.clampToWater, 0, sample); err != nil {
			return err
		}
	}
	return nil
}

func (s *PlotMetadata) AdvanceCurrent(tree *CurrentTree, seconds float32, hostAnimationDisabled bool, sample CurrentTerrainSample) error {
	if s == nil || s.phase != plotActorDone || tree == nil || tree.root != s.root || len(tree.nodes) != len(s.nodes) {
		return errors.New("incomplete Plot frame CURRENT")
	}
	if !hostAnimationDisabled {
		if err := tree.PublishActors(float64(seconds)); err != nil {
			return err
		}
	}
	if err := tree.Update(tree.root, CurrentUpdate{Time: seconds, VisitHidden: true, Controllers: true}); err != nil {
		return err
	}
	if !hostAnimationDisabled && len(s.aligned) != 0 {
		if err := s.alignCurrent(tree, sample); err != nil {
			return err
		}
		return tree.Update(tree.root, CurrentUpdate{VisitHidden: true})
	}
	return nil
}
