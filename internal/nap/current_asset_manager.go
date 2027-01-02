// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strconv"
	"strings"
)

type currentAssetMarkerFrame struct {
	cause  error
	marker *CurrentExtraData
}

func (e *currentAssetMarkerFrame) Error() string { return e.cause.Error() }
func (e *currentAssetMarkerFrame) Unwrap() error { return e.cause }

type currentAssetDetachFrame struct {
	cause  error
	output *plotCurrentAV
}

func (e *currentAssetDetachFrame) Error() string { return e.cause.Error() }
func (e *currentAssetDetachFrame) Unwrap() error { return e.cause }
func (e *currentAssetDetachFrame) finish() error {
	if e == nil || e.output == nil {
		return nil
	}
	if err := releaseCurrentAV(e.output); err != nil {
		return err
	}

	e.output = nil
	return nil
}

func (i *CurrentImport) prepareAssetManager() error {
	for _, marker := range []string{"sound", "effects"} {
		var visit func(int) error
		visit = func(id int) error {
			n := i.tree.nodes[id]

			for j := len(n.children) - 1; j >= 0; j-- {
				if child := n.children[j]; child >= 0 {
					if err := visit(child); err != nil {
						return err
					}
				}
			}
			if n.parent >= 0 && avASCIIName(n.record.Name) == marker {
				if marker == "effects" && i.extensionReport != nil && i.effectSocketGroup(n) {
					if i.effectSockets == nil {
						i.effectSockets = make(map[int]bool)
					}
					i.effectSockets[n.source] = true
					i.extensionReport(fmt.Sprintf("Bonasus extension: %q kept static EFFECTS attachment nodes under #%d", i.rig.sourcePath, n.source))
					return nil
				}
				if err := i.detachAssetMarker(id); err != nil {
					return err
				}
			}
			return nil
		}
		if err := visit(i.root); err != nil {
			return err
		}
	}
	target := &i.tree.nodes[i.root].extras
	var metadata func(int) error
	metadata = func(id int) error {
		n := i.tree.nodes[id]

		for slot := 0; slot < len(n.children); slot++ {
			if child := n.children[slot]; child >= 0 {
				if err := metadata(child); err != nil {
					return err
				}
			}
		}
		if n.extras.issue != "" {
			return unsupportedCurrent("SOURCE metadata: %s", n.extras.issue)
		}
		for slot := 0; slot < len(n.extras.slots); slot++ {
			extra := n.extras.slots[slot]
			if extra.kind != "NiStringExtraData" {
				continue
			}
			mask := assetMetadataMask(extra.value.Text)
			if mask == 0 {
				continue
			}

			for _, marker := range []struct {
				name string
				bit  uint8
			}{
				{"HasAnything", 0xff}, {"HasCut", 1},
				{"HasContourGeometry", 2}, {"HasContourNode", 4},
				{"HasRiver", 8}, {"HasAttach", 16},
			} {
				if mask&marker.bit == 0 {
					continue
				}
				if target.issue != "" {
					return unsupportedCurrent("SOURCE metadata target: %s", target.issue)
				}
				if target.find(marker.name) == nil {
					var extra *CurrentExtraData
					if target.physical {

						var err error
						extra, err = newCurrentExtraData("NiExtraData")
						if err != nil {
							return err
						}

						if err := extra.generatedRawName(marker.name); err != nil {
							return &currentAssetMarkerFrame{cause: err, marker: extra}
						}
					} else {
						extra = &CurrentExtraData{kind: "NiExtraData", name: marker.name, record: -1}
					}

					if err := target.add(extra); err != nil {
						if target.physical {
							return &currentAssetMarkerFrame{cause: err, marker: extra}
						}
						return err
					}
				}
			}
		}
		return nil
	}
	return metadata(i.root)
}

func (i *CurrentImport) effectSocketGroup(group *plotCurrentAV) bool {
	if !i.physicalSource || group.origin != i || group.record.Type != "NiNode" || !group.childStorageKnown || len(group.children) == 0 {
		return false
	}
	parents := map[int]int{group.source: i.tree.nodes[group.parent].source}
	names := make(map[string]int)
	for _, id := range group.children {
		if id < 0 {
			continue
		}
		n := i.tree.nodes[id]
		if n.origin != i || n.record.Type != "NiNode" || !n.namePresent || !n.childStorageKnown {
			return false
		}
		name := avASCIIName(n.record.Name)
		if _, duplicate := names[name]; duplicate || strings.TrimSpace(name) == "" || name == "effects" || name == "sound" {
			return false
		}
		names[name] = n.source
		parents[n.source] = group.source
	}
	if len(names) == 0 {
		return false
	}
	edges := make(map[int]bool)
	for at, record := range i.rig.geometry.Walk.Records {
		if record.Local != nil {
			if id, found := names[avASCIIName(record.Name)]; found && id != at {
				return false
			}
		}
		_, inside := parents[at]
		for _, ref := range record.References {
			if ref.Value < 0 {
				continue
			}
			to := int(ref.Value)
			parent, member := parents[to]
			if inside && (!member || at != group.source) {
				return false
			}
			if member {
				if at != parent || edges[to] || !strings.HasPrefix(ref.Role, "child[") {
					return false
				}
				edges[to] = true
			}
		}
	}
	return len(edges) == len(parents)
}

func (i *CurrentImport) ownsMarkerGeometry(n *plotCurrentAV) bool {
	if !i.physicalSource || !isShaderGeometry(n.record) || len(n.children) != 0 ||
		n.geometry == nil || n.geometry.data == nil || n.shape == nil ||
		n.shape.currentData != n.geometry.data || n.geometry.data.SourceRecord() != recordLink(*n.record, "geometry-data") {
		return false
	}
	props := n.unitProperties
	if props == nil || !props.physical || !props.linked || props.retired {
		return false
	}
	for _, cell := range props.local {
		if cell.origin != nil && (cell.origin != i || cell.physicalProperty() == nil) {
			return false
		}
	}
	return true
}

func (i *CurrentImport) markerMultiTarget(record int, role string, target *plotCurrentAV) bool {
	index, ok := strings.CutPrefix(role, "extra-target[")
	if !ok || !i.physicalSource {
		return false
	}
	index, ok = strings.CutSuffix(index, "]")
	if !ok {
		return false
	}
	slot, err := strconv.ParseUint(index, 10, 16)
	if err != nil {
		return false
	}
	ref, err := i.ControllerReference(record)
	if err != nil {
		return false
	}
	c := ref.controller
	return c != nil && c.life.kind == "NiMultiTargetTransformController" && !c.life.terminal && c.loaded && c.linked &&
		c.multi != nil && !c.multi.targetsFreed && len(c.multi.targets) == int(c.multi.count) &&
		slot < uint64(c.multi.count) && c.multi.targets[slot] == target
}

func (i *CurrentImport) ownsMarkerControllers(n *plotCurrentAV) bool {
	if !i.physicalSource || n.controller == nil || n.effectLifetime == nil || !n.effectLifetime.controllerLinked {
		return false
	}
	for c := n.controller; c != nil; c = c.next {
		if c.life.references != 1 || c.life.terminal || c.target != n || c.manager != nil {
			return false
		}
	}
	return true
}

func ownMarkerController(n *plotCurrentAV, record int, role string) bool {
	if role != "target" {
		return false
	}
	for c := n.controller; c != nil; c = c.next {
		if c.record == record {
			return true
		}
	}
	return false
}

func (i *CurrentImport) detachAssetMarker(id int) error {
	n := i.tree.nodes[id]
	fail := func(detail string) error {
		return unsupportedCurrent("SOURCE marker detach at AV %d requires %s", id, detail)
	}
	geometry := i.ownsMarkerGeometry(n)
	if n.origin != i || (!geometry && (!currentPlainNodeBody(n.record.Type) || n.shape != nil)) || n.skin != nil ||
		n.switchState != nil || n.replaced || n.replacement != 0 || i.actor != nil {
		return fail("its typed owning receiver")
	}
	owningSubtree := false
	for _, child := range n.children {
		owningSubtree = owningSubtree || child >= 0
	}
	physicalChildren := i.physicalSource && n.childStorageKnown
	if owningSubtree && !physicalChildren {
		return fail("its physical SOURCE subtree owner")
	}
	if n.extras.issue != "" {
		return fail(n.extras.issue)
	}
	controllers := i.ownsMarkerControllers(n)
	for _, ref := range n.record.References {
		if ref.Value >= 0 && !strings.HasPrefix(ref.Role, "extra[") &&
			!(controllers && ref.Role == "controller") &&
			!(physicalChildren && strings.HasPrefix(ref.Role, "child[")) &&
			!(geometry && (ref.Role == "geometry-data" || strings.HasPrefix(ref.Role, "property["))) {
			return fail("its outgoing " + ref.Role + " lifetime")
		}
	}

	parent := i.tree.nodes[n.parent]

	if geometry && (parent.record == nil || !currentPlainNodeBody(parent.record.Type)) {
		return fail("its plain NiNode parent dispatch")
	}
	if i.runtime != nil || physicalChildren || geometry {
		if !i.physicalSource || !parent.childStorageKnown {
			return fail("its physical SOURCE parent owner")
		}
		if _, err := currentAVLifetimeOf(n); err != nil {
			return fail("its physical SOURCE AV owner")
		}
	}
	links := 0
	for record, source := range i.rig.geometry.Walk.Records {
		for _, ref := range source.References {
			if int(ref.Value) != n.source {
				continue
			}
			if record == parent.source && strings.HasPrefix(ref.Role, "child[") {
				links++
			} else if !i.markerMultiTarget(record, ref.Role, n) && !(controllers && ownMarkerController(n, record, ref.Role)) {
				return fail("its incoming " + ref.Role + " lifetime")
			}
		}
	}
	if links != 1 {
		return fail("one distinct physical parent edge")
	}
	output, err := i.tree.detachAVOutput(id)
	if err != nil {
		return err
	}
	if output != nil {
		if err := releaseCurrentAV(output); err != nil {
			return &currentAssetDetachFrame{cause: err, output: output}
		}
	}
	return nil
}

func assetMetadataMask(text string) uint8 {
	text, _, _ = strings.Cut(text, "\x00")
	var mask uint8
	for _, token := range strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\r' || r == '\n' || r == '\t' }) {
		token = avASCIIName(token)
		switch {
		case token == "cuttree":
			mask |= 1
		case token == "contourgeometry" || token == "contourgeometryusez":
			mask |= 2
		case token == "contournode" || token == "contourtiltnode":
			mask |= 4
		case strings.HasPrefix(token, "riverbase"):
			mask |= 8
		case strings.HasPrefix(token, "attach:"):
			mask |= 16
		}
	}
	return mask
}
