// SPDX-License-Identifier: MIT
package nap

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"bonasusx5/internal/lsystem"
)

const CurrentChannelAuditVersion = "v3-material-color-producers"

type CurrentChannelAudit struct {
	Block int

	Names [5]string

	BindingNames        [5]string
	Interpolator        int32
	InterpolatorType    string
	Priority            uint8
	ModelBound          bool
	PhysicalControllers []int
	Morph               *CurrentMorphChannelAudit `json:",omitempty"`
	Issue               string
}

func AuditCurrentChannels(clip *Clip, actor *CurrentActor, file *KFFile, sequence *KFSequence) []CurrentChannelAudit {
	if file == nil || sequence == nil {
		return nil
	}
	out := make([]CurrentChannelAudit, len(sequence.Blocks))
	used := make(map[int]bool)
	var palette map[string]int
	if clip != nil {
		palette, _ = clip.rig.palette(fileRoot(clip))
	}
	for k, block := range sequence.Blocks {
		row := CurrentChannelAudit{Block: k, Interpolator: block.Interpolator, Priority: block.Priority}
		names, err := file.BlockNames(block)
		row.Names = names
		if err != nil {
			row.Issue = err.Error()
			out[k] = row
			continue
		}
		names, err = file.runtimeBlockNames(block)
		row.BindingNames = names
		if err != nil {
			row.Issue = err.Error()
			out[k] = row
			continue
		}
		if block.Interpolator >= 0 && int(block.Interpolator) < len(file.Records) {
			row.InterpolatorType = file.Records[block.Interpolator].Type
		}
		if names[2] == "NiGeomMorpherController" {
			auditCurrentMorphChannel(&row, k, clip, actor, file, sequence, palette, used)
			out[k] = row
			continue
		}
		if clip == nil {
			row.Issue = "model binding unavailable"
			out[k] = row
			continue
		}
		node, ok := palette[names[0]]
		if !ok {
			row.Issue = "authored target absent from model palette"
			out[k] = row
			continue
		}
		if names[2] == "NiPSysEmitterCtlr" {
			for _, emitter := range clip.emitters {
				if emitter.system == int32(node) && int(emitter.modifier) < len(clip.rig.geometry.Walk.Records) && clip.rig.geometry.Walk.Records[emitter.modifier].Name == names[3] {
					row.ModelBound = names[4] == "BirthRate" && emitter.rate != nil || names[4] == "EmitterActive" && (emitter.inactive != nil || emitter.activeKeys != nil)
				}
			}
		} else {
			for n := range clip.bindings {
				b := &clip.bindings[n]
				if used[n] || b.node != node || b.controllerKind != names[2] || b.controllerID != names[3] || b.propertyKind != names[1] {
					continue
				}
				used[n], row.ModelBound = true, true
				if actor != nil && actor.currentActorManager != nil && actor.currentControllerBank != nil {
					for id, controller := range actor.currentControllerBank.controllers {
						for _, target := range controller.targets {
							if sameCurrentBindingSource(target.track, b) {
								row.PhysicalControllers = append(row.PhysicalControllers, id)
							}
						}
					}
				}
				break
			}
		}
		sort.Ints(row.PhysicalControllers)
		if !row.ModelBound {
			row.Issue = "authored block omitted by model binding"
		} else if len(row.PhysicalControllers) == 0 {
			row.Issue = "no physical CURRENT producer"
		}
		out[k] = row
	}
	return out
}

func fileRoot(c *Clip) string {
	if c.master < 0 || c.master >= len(c.rig.geometry.Walk.Records) {
		return ""
	}
	return c.rig.geometry.Walk.Records[c.master].Name
}

const CurrentStateAuditVersion = "v10-physical-multi-inputs"

type CurrentStateAudit struct {
	Version                          string
	Objects, Imports                 int
	GeometryOwners, GeometryBindings int
	TextureOwners, TextureBindings   int
	Digest                           string
}

type currentAuditNodeState struct {
	ID, Source, Parent int
	Flags              uint32
	Children           []int
	Local, World       lsystem.DefinitionTransform
	Bound              lsystem.SceneBound
}
type currentAuditControllerClock struct {
	First, Last, Accumulated, Scaled float32
	Key                              int
	Forced                           bool
}
type currentAuditBoolInputState struct {
	Value    byte
	Key      int
	Last     uint32
	Timeline *CurrentBoolTimelineState `json:",omitempty"`
}
type currentAuditFloatInputState struct {
	Value float32
	Key   int
	Last  float32
}
type currentAuditPoint3InputState struct {
	Value [3]float32
	Key   int
	Last  float32
}
type currentAuditLookAtInputState struct {
	Value  KFTransform
	Last   float32
	Target int
	Bound  bool
}
type currentAuditProperties struct {
	Compact           *CurrentCompactStateAudit `json:",omitempty"`
	Lights            map[int32]*CurrentLightState
	LightClocks       map[int32]currentAuditControllerClock
	InlineClocks      map[int32]currentAuditControllerClock
	CandidateClocks   map[int]currentAuditControllerClock `json:",omitempty"`
	BoolInputs        map[int32]currentAuditBoolInputState
	FloatInputs       map[int32]currentAuditFloatInputState  `json:",omitempty"`
	Point3Inputs      map[int32]currentAuditPoint3InputState `json:",omitempty"`
	LookAtInputs      map[int32]currentAuditLookAtInputState `json:",omitempty"`
	MaterialRevisions map[int32]uint32
	Materials         map[int32]*NIFMaterialPropertyRaw
	Textures          map[int32]*NIFTexturingPropertyRaw
}
type currentStateAuditSnapshot struct {
	Nodes        []currentAuditNodeState
	Properties   []currentAuditProperties
	Geometry     CurrentGeometryStateAudit
	Textures     CurrentTextureStateAudit
	MultiTargets CurrentMultiTargetAudit
}

func (s *CurrentTree) captureStateAudit(cells map[*currentBlend]int) (currentStateAuditSnapshot, error) {
	var snapshot currentStateAuditSnapshot
	geometry, err := s.AuditGeometryData()
	if err != nil {
		return currentStateAuditSnapshot{}, err
	}
	snapshot.Geometry = geometry
	textures, err := s.AuditTextureTransforms()
	if err != nil {
		return currentStateAuditSnapshot{}, err
	}
	snapshot.Textures = textures
	snapshot.MultiTargets, err = s.auditMultiTargets(cells)
	if err != nil {
		return currentStateAuditSnapshot{}, err
	}
	for id, n := range s.nodes {
		if n == nil {
			continue
		}
		snapshot.Nodes = append(snapshot.Nodes, currentAuditNodeState{id, n.source, n.parent, uint32(n.flags), n.children, n.local, n.world, n.bound})
	}
	for _, i := range s.imports {
		row := currentAuditProperties{Lights: i.lightValues, LightClocks: make(map[int32]currentAuditControllerClock, len(i.lightControls))}
		for id, c := range i.lightControls {
			row.LightClocks[id] = currentAuditControllerClock{c.state.first, c.state.last, c.state.accumulated, c.state.scaled, c.state.key, c.state.forced}
		}
		if i.controls != nil && i.controls.Pose != nil {
			row.MaterialRevisions, row.Materials, row.Textures = i.controls.materialRevisions, i.controls.Pose.materials, i.controls.Pose.textures
			row.InlineClocks = make(map[int32]currentAuditControllerClock, len(i.controls.states))
			for k, state := range i.controls.states {
				if i.controls.source == nil || k >= len(i.controls.source.channels) {
					return currentStateAuditSnapshot{}, fmt.Errorf("invalid physical inline clock ownership")
				}
				id := i.controls.source.channels[k].controller
				row.InlineClocks[id] = currentAuditControllerClock{state.first, state.last, state.accumulated, state.scaled, state.key, state.forced}
			}
			for id, state := range i.controls.managedStates {
				if _, exists := row.InlineClocks[id]; exists {
					continue
				}
				if state == nil {
					return currentStateAuditSnapshot{}, fmt.Errorf("invalid physical managed clock ownership")
				}
				row.InlineClocks[id] = currentAuditControllerClock{state.first, state.last, state.accumulated, state.scaled, state.key, state.forced}
			}
			row.BoolInputs = make(map[int32]currentAuditBoolInputState, len(i.controls.bools))
			for id, state := range i.controls.bools {
				value := observeCurrentBoolInput(state)
				if value == nil {
					return currentStateAuditSnapshot{}, fmt.Errorf("invalid physical Bool input ownership")
				}
				row.BoolInputs[id] = currentAuditBoolInputState{Value: value.Value, Key: value.Cursor, Last: math.Float32bits(value.Last), Timeline: value.Timeline}
			}
			row.FloatInputs = make(map[int32]currentAuditFloatInputState, len(i.controls.floats))
			for id, state := range i.controls.floats {
				row.FloatInputs[id] = currentAuditFloatInputState{state.value, state.key, state.last}
			}
			row.Point3Inputs = make(map[int32]currentAuditPoint3InputState, len(i.controls.points))
			for id, state := range i.controls.points {
				row.Point3Inputs[id] = currentAuditPoint3InputState{state.value, state.key, state.last}
			}
			row.LookAtInputs = make(map[int32]currentAuditLookAtInputState, len(i.controls.lookAts))
			for id, state := range i.controls.lookAts {
				row.LookAtInputs[id] = currentAuditLookAtInputState{state.value, state.last, state.target, state.bound}
			}
		}
		if i.actor != nil {
			compact := i.actor.compactState(false)
			if len(compact.Namespaces) != 0 {
				row.Compact = &compact
			}
			if manager := i.actor.currentActorManager; manager != nil && manager.currentControllerBank != nil {
				for id, controller := range manager.created {
					if controller.single == nil {
						continue
					}
					if row.CandidateClocks == nil {
						row.CandidateClocks = make(map[int]currentAuditControllerClock)
					}
					state := controller.single.state
					row.CandidateClocks[id] = currentAuditControllerClock{state.first, state.last, state.accumulated, state.scaled, state.key, state.forced}
				}
			}
		}
		snapshot.Properties = append(snapshot.Properties, row)
	}
	return snapshot, nil
}

func (s *CurrentTree) AuditState() (CurrentStateAudit, error) {
	snapshot, err := s.captureStateAudit(nil)
	if err != nil {
		return CurrentStateAudit{}, err
	}
	b, err := json.Marshal(snapshot)
	if err != nil {
		return CurrentStateAudit{}, fmt.Errorf("nonfinite or invalid retained CURRENT: %w", err)
	}
	hash := sha256.Sum256(b)
	return CurrentStateAudit{Version: CurrentStateAuditVersion, Objects: len(snapshot.Nodes), Imports: len(s.imports), GeometryOwners: len(snapshot.Geometry.Data), GeometryBindings: len(snapshot.Geometry.Bindings), TextureOwners: len(snapshot.Textures.Properties), TextureBindings: len(snapshot.Textures.Bindings), Digest: hex.EncodeToString(hash[:])}, nil
}

func sameCurrentBindingSource(current, source *trackBinding) bool {
	if current == source {
		return current != nil
	}

	if current != nil && source != nil && source.controllerKind == "NiMaterialColorController" {
		return source.color != nil && current.color == source.color &&
			source.sourceInput.file != nil && current.sourceInput == source.sourceInput &&
			current.node == source.node && current.controllerKind == source.controllerKind &&
			current.controllerID == source.controllerID && current.propertyKind == source.propertyKind &&
			source.propertyKind == "NiMaterialProperty" && current.point == source.point &&
			current.scalar == nil && source.scalar == nil && current.uv == nil && source.uv == nil
	}
	if current == nil || source == nil || source.scalar == nil || current.scalar != source.scalar ||
		current.node != source.node || current.controllerKind != source.controllerKind ||
		current.controllerID != source.controllerID || current.propertyKind != source.propertyKind ||
		source.color != nil || current.color != nil {
		return false
	}
	switch source.controllerKind {
	case "NiAlphaController":
		return source.propertyKind == "NiMaterialProperty" && source.uv == nil && current.uv == nil
	case "NiTextureTransformController":
		return source.propertyKind == "NiTexturingProperty" && source.uv != nil && current.uv != nil
	default:
		return false
	}
}
