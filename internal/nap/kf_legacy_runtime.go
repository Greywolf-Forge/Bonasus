// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type KFSequenceTiming struct {
	Weight, Frequency, Start, Stop float32
	Cycle                          uint32
}

func (f *KFFile) legacyNamedSequence() bool {
	return f != nil && (f.VersionCode == 0x0a000100 || f.VersionCode == 0x0a010000)
}

func (f *KFFile) SequenceTiming(s *KFSequence) (KFSequenceTiming, error) {
	if f == nil || s == nil {
		return KFSequenceTiming{}, errors.New("nil KF sequence source")
	}
	t := KFSequenceTiming{Weight: s.Weight, Frequency: s.Frequency, Start: s.Start, Stop: s.Stop, Cycle: s.Cycle}
	if !f.legacyNamedSequence() {
		return t, nil
	}
	if len(s.Blocks) > math.MaxUint16 {
		return t, unsupportedCurrent("legacy KF controlled block count exceeds source uint16")
	}
	t = KFSequenceTiming{Weight: 1, Frequency: 1, Start: math.MaxFloat32, Stop: -math.MaxFloat32}
	for i, b := range s.Blocks {
		if b.Controller < 0 || int(b.Controller) >= len(f.Records) || f.Records[b.Controller].Controller == nil {
			return t, fmt.Errorf("legacy KF head %d has no time controller", i)
		}
		c := f.Records[b.Controller].Controller
		if !finite32(c.Start) || !finite32(c.Stop) {
			return t, unsupportedCurrent("legacy KF head %d has nonfinite time bounds", i)
		}

		if c.Start < t.Start {
			t.Start = c.Start
		}
		if c.Stop > t.Stop {
			t.Stop = c.Stop
		}
		if i == 0 {
			t.Frequency = c.Frequency
			t.Cycle = uint32(c.Flags>>1) & 3
			if t.Cycle != 0 && t.Cycle != 2 {
				t.Cycle = 0
			}
		}
	}
	if t.Start == math.MaxFloat32 && t.Stop == -math.MaxFloat32 {
		t.Start, t.Stop = 0, 0
	}
	return t, nil
}

func legacyKFNames(name string) ([5]string, error) {
	names, _, err := legacyKFNameParts(name)
	return names, err
}

func legacyKFNameParts(name string) ([5]string, bool, error) {
	var names [5]string
	propertyPresent := false
	name, _, _ = strings.Cut(name, "\x00")
	if len(name) > 259 {
		name = name[:259]
	}
	node, rest, split := strings.Cut(name, "\n")
	names[0] = node
	if split {
		marker, property, complete := strings.Cut(rest, "\n")
		if !complete {
			return names, false, errors.New("legacy KF name lacks its second LF separator")
		}
		if marker == "PROP" {
			names[1] = property
			propertyPresent = true
		}
	}
	return names, propertyPresent, nil
}

func (f *KFFile) runtimeBlockNames(block KFBlock) ([5]string, error) {
	if !f.legacyNamedSequence() {
		return f.BlockNames(block)
	}
	if block.Controller < 0 || int(block.Controller) >= len(f.Records) || f.Records[block.Controller].Controller == nil {
		return [5]string{}, errors.New("legacy KF named block has no controller")
	}
	names, err := legacyKFNames(block.Names[0])
	if err != nil {
		return names, err
	}
	names[2] = f.Records[block.Controller].Type
	if names[2] == "NiKeyframeController" {

		names[2] = "NiTransformController"
	}
	switch names[2] {
	case "NiMaterialColorController":
		head := &f.Records[block.Controller]
		if head.Control == nil {
			return names, errors.New("legacy MaterialColor lacks its loaded selector")
		}
		_, selector, err := loadCurrentMaterialColor(*head.Controller, f.VersionCode, head.Control.ColorTarget)
		if err != nil {
			return names, err
		}
		names[3] = currentMaterialColorDescriptor(selector)
	case "NiTextureTransformController":
		head := &f.Records[block.Controller]
		if head.Control == nil {
			return names, errors.New("legacy Texture lacks its loaded selector")
		}
		names[3], err = currentTextureControllerDescriptor(head.Control.ShaderMap, uint16(head.Control.TextureSlot), head.Control.Operation)
		if err != nil {
			return names, err
		}
	case "NiTransformController", "NiVisController", "NiAlphaController":

	case "NiGeomMorpherController":

	default:
		return names, unsupportedCurrent("legacy KF %s requires its source interpolator count/descriptor conversion", names[2])
	}
	return names, nil
}

func (c *Clip) bindLegacyNamed(f *KFFile, s *KFSequence, palette map[string]int) error {
	linked, err := f.legacyTransformLink()
	if err != nil {
		return err
	}
	blocks, hasMorph, err := f.legacyControlledBlocks(s)
	if err != nil {
		return err
	}
	c.hasMorph = hasMorph
	for _, descriptor := range blocks {
		c.blockNames = append(c.blockNames, descriptor.names)
		if descriptor.null {
			continue
		}
		index := descriptor.head
		block := s.Blocks[index]
		head := &f.Records[block.Controller]
		names := descriptor.names

		node, found := palette[names[0]]
		if !found {
			continue
		}
		ctrl := head.Controller
		if ctrl.Interpolator != -1 {
			return unsupportedCurrent("legacy KF head %d has a foreign interpolator source", index)
		}
		var data *KFRecord
		if ctrl.Data != -1 {
			if ctrl.Data < 0 || int(ctrl.Data) >= len(f.Records) {
				return fmt.Errorf("legacy KF head %d has invalid Data", index)
			}
			data = &f.Records[ctrl.Data]
		}
		b := trackBinding{node: node, material: -1, controllerKind: names[2], propertyKind: names[1], sourceInput: currentKFInputIdentity{file: f, record: block.Controller, constructed: true}, sourceController: block.Controller}
		switch {
		case descriptor.morph && names[1] == "":
			b.sourceInput = descriptor.input
			b.scalar = &scalarTrack{}
			name := currentMorphTargetName{value: names[4], present: true}
			b.morphName = &name
		case names[2] == "NiTransformController" && names[1] == "":
			input := linked.inputs[block.Controller]
			if input == nil {
				return fmt.Errorf("legacy KF head %d lacks its physical Link input", index)
			}
			b.curve = input.data
			if input.pose != currentLegacyUnsetTransform() {
				pose := input.pose
				b.pose = &pose
			}
			if b.curve != nil {
				if err := b.prepareCurve(); err != nil {
					return fmt.Errorf("legacy KF head %d: %w", index, err)
				}
			}
		case names[2] == "NiVisController" && names[1] == "":
			b.boolSource, err = currentLegacyVisInput(block.Controller, data)
			if err != nil {
				return fmt.Errorf("legacy KF head %d: %w", index, err)
			}
			b.visibilityKeys = b.boolSource.keys
			if b.boolSource.keys == nil && b.boolSource.value != 2 {
				hidden := b.boolSource.value == 0
				b.hide = &hidden
			}
		case names[2] == "NiMaterialColorController" && names[1] == "NiMaterialProperty":
			b.material = c.rig.localProperty(node, names[1])
			input, err := currentLegacyKFMaterialColorInput(b.sourceInput)
			if err != nil {
				return fmt.Errorf("legacy KF head %d: %w", index, err)
			}
			b.controllerID = names[3]
			b.color = &materialColor{id: names[3], posed: input.value, track: input.keys}
		case names[2] == "NiTextureTransformController" && names[1] == "NiTexturingProperty":

			b.scalar = &scalarTrack{}
			b.controllerID = names[3]
		case names[2] == "NiAlphaController" && names[1] == "NiMaterialProperty":
			b.material = c.rig.localProperty(node, names[1])
			b.scalar = &scalarTrack{}
			if data != nil {
				if data.Type != "NiFloatData" || data.Track == nil {
					return fmt.Errorf("legacy KF head %d does not select scalar data", index)
				}
				keys := tcbChannel(*data.Track)
				if err := validateTrack(keys); err != nil {
					return fmt.Errorf("legacy KF head %d: %w", index, err)
				}
				if legacyConstantKeys(*data.Track, 1) {
					value := data.Track.Keys[0].Value[0]
					b.scalar.posed = &value
				} else if len(keys.Keys) != 0 {
					b.scalar.keys = &keys
				}
			}
		default:
			return unsupportedCurrent("legacy KF head %d requires conversion of %s on %s", index, head.Type, names[1])
		}
		c.bindings = append(c.bindings, b)
	}
	return nil
}

func legacyConstantKeys(track KFTrack, components int) bool {
	if len(track.Keys) == 0 {
		return false
	}
	if len(track.Keys) == 1 {
		return true
	}
	if track.Mode != 1 && track.Mode != 5 {
		return false
	}
	first := track.Keys[0].Value
	for _, key := range track.Keys[1:] {
		for component := range components {
			if first[component] != key.Value[component] {
				return false
			}
		}
	}
	return true
}
