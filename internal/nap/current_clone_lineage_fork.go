// SPDX-License-Identifier: MIT
package nap

import "maps"

func (l *currentCloneLineage) fork() (*currentCloneLineage, error) {
	if l == nil || l.source == nil || l.tree == nil || l.animation == nil ||
		l.animation.actorGraphs == nil || l.animation.compacts == nil {
		return nil, unsupportedCurrent("Plot change lacks its completed Clone correspondence")
	}
	if l.animation.issue != nil {
		return nil, l.animation.issue
	}
	if l.animation.compacts.issue != nil {
		return nil, l.animation.compacts.issue
	}
	next := *l
	next.origins = maps.Clone(l.origins)
	m := *l.animation
	next.animation = &m
	m.legacyModifiers = maps.Clone(m.legacyModifiers)
	m.controllers = maps.Clone(m.controllers)
	m.blends = maps.Clone(m.blends)
	m.inputs = maps.Clone(m.inputs)
	m.point3Inputs = maps.Clone(m.point3Inputs)
	m.data = maps.Clone(m.data)
	m.uvDatas = maps.Clone(m.uvDatas)
	m.morphDataCopies = maps.Clone(m.morphDataCopies)
	m.scalars = maps.Clone(m.scalars)
	m.keyData.copied = maps.Clone(m.keyData.copied)
	m.xyz = maps.Clone(m.xyz)
	compact := *m.compacts
	compact.data = maps.Clone(compact.data)
	compact.basis = maps.Clone(compact.basis)
	compact.records = maps.Clone(compact.records)
	compact.inputs = maps.Clone(compact.inputs)
	m.compacts = &compact
	m.avs = maps.Clone(m.avs)
	m.skins = maps.Clone(m.skins)
	m.managers = maps.Clone(m.managers)
	m.managerGraphs = maps.Clone(m.managerGraphs)
	m.avPalettes = maps.Clone(m.avPalettes)
	m.paletteEntries = maps.Clone(m.paletteEntries)
	m.sequences = maps.Clone(m.sequences)
	m.sequenceGraphs = maps.Clone(m.sequenceGraphs)
	m.palettes = maps.Clone(m.palettes)
	m.paletteBuffers = maps.Clone(m.paletteBuffers)
	m.sequenceSlots = maps.Clone(m.sequenceSlots)
	m.kfSources = maps.Clone(m.kfSources)
	m.clips = maps.Clone(m.clips)
	m.tracks = maps.Clone(m.tracks)
	m.extras = maps.Clone(m.extras)
	m.kfmTools = maps.Clone(m.kfmTools)
	m.kfmResourceQueries = maps.Clone(m.kfmResourceQueries)
	m.kfmResourceBuffers = maps.Clone(m.kfmResourceBuffers)
	m.kfmActions = maps.Clone(m.kfmActions)
	m.kfmTransitions = maps.Clone(m.kfmTransitions)
	m.kfmTextPairs = maps.Clone(m.kfmTextPairs)
	m.kfmGroups = maps.Clone(m.kfmGroups)
	m.kfmActionEntries = maps.Clone(m.kfmActionEntries)
	m.kfmTransitionEntries = maps.Clone(m.kfmTransitionEntries)
	m.kfmGroupEntries = maps.Clone(m.kfmGroupEntries)
	m.kfmLoadFrames = maps.Clone(m.kfmLoadFrames)
	m.kfmMetadata = maps.Clone(m.kfmMetadata)
	m.actorGraphs = make(map[*CurrentActor]*currentActorGraphCopy, len(l.animation.actorGraphs))
	for source, graph := range l.animation.actorGraphs {
		if graph == nil || graph.source != source || graph.animation != l.animation || graph.actor == nil {
			return nil, unsupportedCurrent("Plot change has an incomplete Actor Clone context")
		}
		copy := *graph
		copy.animation, copy.origins = &m, next.origins
		copy.banks = maps.Clone(graph.banks)
		copy.controllers = maps.Clone(graph.controllers)
		copy.sequences = maps.Clone(graph.sequences)
		m.actorGraphs[source] = &copy
	}
	return &next, nil
}
