// SPDX-License-Identifier: MIT
package nap

type CurrentPoint3InputState struct {
	Value       [3]float32
	Cursor      int
	Last        float32
	CompactPose bool `json:",omitempty"`
}

type CurrentLookAtInputState struct {
	Translation [3]float32
	Rotation    [4]float32
	Scale, Last float32
	Target      int
	Bound       bool
	Children    []CurrentLookAtChildState `json:",omitempty"`
}

type CurrentLookAtChildState struct {
	Role         string
	SourceRecord int32
	Point3       *CurrentPoint3InputState `json:",omitempty"`
	Float        *CurrentFloatInputState  `json:",omitempty"`
}

func (a *CurrentActor) observeLookAtInput(id currentKFInputIdentity) *CurrentLookAtInputState {
	state := a.lookAts[id]
	if state == nil {
		return nil
	}
	out := &CurrentLookAtInputState{Translation: state.value.Translation, Rotation: state.value.Rotation, Scale: state.value.Scale, Last: state.last, Target: state.target, Bound: state.bound}
	for _, link := range []struct {
		role   string
		record int32
	}{{"translation", state.source.Translation}, {"roll", state.source.Roll}, {"scale", state.source.Scale}} {
		if link.record < 0 {
			continue
		}
		child := CurrentLookAtChildState{Role: link.role, SourceRecord: link.record}
		input := currentKFInputIdentity{file: id.file, record: link.record}
		if point := a.points[input]; point != nil {
			child.Point3 = &CurrentPoint3InputState{Value: point.value, Cursor: point.key, Last: point.last, CompactPose: point.source != nil && point.source.compactPose}
		}
		if scalar := a.floats[input]; scalar != nil {
			child.Float = &CurrentFloatInputState{Value: scalar.value, Cursor: scalar.key, Last: scalar.last, CompactPose: scalar.source != nil && scalar.source.compactPose}
		}
		out.Children = append(out.Children, child)
	}
	return out
}
