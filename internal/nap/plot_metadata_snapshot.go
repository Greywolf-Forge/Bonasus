// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"maps"
	"slices"

	"bonasusx5/internal/lsystem"
)

func (s *PlotMetadata) Snapshot(clone func(*CurrentTree) (*CurrentTree, error)) (*PlotMetadata, error) {
	if !s.validMetadataTree() || s.phase != plotActorDone || clone == nil {
		return nil, errors.New("Plot snapshot requires completed CURRENT phases")
	}
	source := s.CurrentTree
	if source == nil || s.publication != nil && s.publication.tree != source {
		return nil, errors.New("Plot snapshot lost its publication tree identity")
	}
	if s.sourceLineage != nil && s.sourceLineage.busy {
		return nil, errors.New("Plot snapshot overlaps an active SOURCE graph capture")
	}
	request := source.beginPublicationClone(true)
	if request == nil {
		return nil, errors.New("Plot snapshot already has an active clone call")
	}

	var copies map[*CurrentTree]*currentCloneLineage
	if s.sourceOwner == s && s.publication == nil {

		request.plotSourceDraw = true
		request.plotSourceDrawErr = s.checkPlotSourceDrawPublication()
		if source.cloneLineageSink != nil {
			source.plotCloneRequest = nil
			return nil, errors.New("Plot snapshot already has an active correspondence capture")
		}
		copies = make(map[*CurrentTree]*currentCloneLineage)
		source.cloneLineageSink = func(copy *currentCloneLineage) { copies[copy.tree] = copy }
	}
	defer func() {
		if copies != nil {
			source.cloneLineageSink = nil
		}
		source.plotCloneRequest = nil
	}()
	tree, err := clone(source)
	if err != nil {
		return nil, err
	}
	if s.CurrentTree != source || !tree.consumePublicationClone(request) {
		return nil, errors.New("Plot publication requires the direct CURRENT clone of its active source call")
	}
	if tree == nil || tree == s.CurrentTree || tree.root != s.root || len(tree.nodes) != len(s.nodes) ||
		!tree.valid(tree.root) || !tree.nodes[tree.root].effectSnapshot {
		return nil, errors.New("Plot publication did not receive its detached CURRENT tree")
	}
	var sourceCopy *currentCloneLineage
	if copies != nil {
		sourceCopy = copies[tree]
		if sourceCopy == nil || sourceCopy.source != source || sourceCopy.tree != tree || sourceCopy.animation == nil {
			return nil, errors.New("Plot publication lost its exact completed Clone correspondence")
		}
	}
	out := *s
	out.sourceOwner, out.sourceLineage = nil, nil
	out.CurrentTree, out.metadataTree, out.attach = tree, tree, nil
	out.actorSchedule = slices.Clone(s.actorSchedule)
	out.aligned = slices.Clone(s.aligned)
	out.diagnostics = slices.Clone(s.diagnostics)
	out.contours = slices.Clone(s.contours)
	for index := range out.contours {
		row := &out.contours[index]
		if row.PlotContourGeometry == nil || !tree.valid(row.Object) || tree.nodes[row.Object].shape == nil {
			return nil, errors.New("Plot snapshot lost a registered geometry")
		}
		geometry := *row.PlotContourGeometry
		geometry.Shape = tree.nodes[row.Object].currentShape()
		geometry.RelativeZ = slices.Clone(geometry.RelativeZ)
		geometry.remainingDepth = nil
		row.PlotContourGeometry = &geometry
		if row.contourRecord != nil {
			value := *row.contourRecord
			row.contourRecord = &value
		}
		if sourceCopy != nil {

			row.draw = s.capturePlotContourPublication(index, tree, sourceCopy)
		}
	}
	if s.cuts != nil {
		cut := *s.cuts
		cut.circles = slices.Clone(cut.circles)
		memo := make(map[*lsystem.Circle]*lsystem.Circle, len(cut.circles))
		for index, record := range s.cuts.circles {
			if record == nil {
				continue
			}
			copied := memo[record]
			if copied == nil {
				value := *record
				copied = &value
				memo[record] = copied
			}
			cut.circles[index] = copied
		}
		for index := range cut.hidden {
			cut.hidden[index] = maps.Clone(cut.hidden[index])
		}
		out.cuts = &cut
	}
	out.publication = &plotCurrentPublication{tree: tree}
	if sourceCopy != nil {
		s.sourceLineage = &plotCurrentSourceLineage{owner: s, publication: out.publication, copy: sourceCopy}
	}
	return &out, nil
}
