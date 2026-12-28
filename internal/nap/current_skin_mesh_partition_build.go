// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

type CurrentMeshSkinPartitionBuild struct {
	builder               *currentSkinPartitionBuild
	built, captureStarted bool
	cause                 error
}

func (f *CurrentMeshSkinPartitionBuild) Error() string {
	if f.cause != nil {
		return fmt.Sprintf("physical Mesh Partition build pending: %v", f.cause)
	}
	return "physical Mesh Partition build/capture remains pending"
}
func (f *CurrentMeshSkinPartitionBuild) Unwrap() error        { return f.cause }
func (f *CurrentMeshSkinPartitionBuild) stop(err error) error { f.cause = err; return f }
func (f *CurrentMeshSkinPartitionBuild) Pending() bool        { return f != nil && f.builder != nil }

func (skin CurrentSkinReference) BeginMeshPartitionBuild(geometry CurrentAVReference) (*CurrentMeshSkinPartitionBuild, bool, error) {
	s := skin.state
	if s == nil || s.current == nil || s.current.snapshot || s.current.terminal {
		return nil, false, unsupportedCurrent("Mesh Partition build requires its captured physical Skin")
	}
	data := s.data
	if data == nil {
		return nil, false, nil
	}
	if data.current == nil || data.current.snapshot || data.current.terminal || !data.boneCountKnown {
		return nil, false, unsupportedCurrent("Mesh Partition build cannot read physical SkinData+40")
	}
	maxBones := max(data.boneCount, uint32(4))
	if err := geometry.live(); err != nil {
		return nil, false, err
	}
	if geometry.node.geometry == nil {
		return nil, false, unsupportedCurrent("Mesh Partition build requires the selected physical Geometry")
	}
	p := &currentSkinPartition{
		current:   &currentSkinLifetime{kind: "NiSkinPartition", issuer: geometry.node.geometry.issuer},
		resources: &currentSkinPartitionResources{},
		value:     NIFSkinPartitionRaw{RecordIndex: math.MaxUint32},
	}
	f := &CurrentMeshSkinPartitionBuild{builder: &currentSkinPartitionBuild{partition: p}}
	data = s.data
	geometryData, err := geometry.PhysicalGeometryData()
	if err != nil {
		return f, false, f.stop(err)
	}
	ok, err := f.builder.build(geometryData, data, uint8(maxBones), 4, false)
	if err != nil {
		return f, false, f.stop(err)
	}
	if !ok {

		issuer := p.current.issuer
		if issuer == nil {
			return f, false, f.stop(unsupportedCurrent("Mesh source-false raw allocation lacks its process diagnostic root"))
		}
		issuer.profileMu.Lock()
		issuer.unpublishedMeshPartitions = append(issuer.unpublishedMeshPartitions, p)
		issuer.profileMu.Unlock()
		return nil, false, nil
	}
	f.built = true
	return f, true, nil
}

func (f *CurrentMeshSkinPartitionBuild) BeginCapture() (CurrentSkinPartitionReference, error) {
	if !f.Pending() || !f.built || f.builder.partition == nil {
		return CurrentSkinPartitionReference{}, unsupportedCurrent("Mesh Partition capture lacks its completed raw build")
	}
	l := f.builder.partition.current
	if f.captureStarted || l == nil || l.snapshot || l.terminal || l.retired || l.references != 0 {
		return CurrentSkinPartitionReference{}, unsupportedCurrent("Mesh capture requires its live unadopted raw allocation")
	}
	f.captureStarted = true
	return CurrentSkinPartitionReference{f.builder.partition}, nil
}

func (f *CurrentMeshSkinPartitionBuild) FinishCapture(member CurrentSkinPartitionReference) error {
	if !f.Pending() || !f.built || !f.captureStarted || member.state != f.builder.partition {
		return unsupportedCurrent("Mesh Partition capture lost its exact raw receiver")
	}
	l := member.state.current
	if l == nil || l.snapshot || l.terminal || l.references == 0 {
		return unsupportedCurrent("Mesh Partition capture must finish the helper's actual retain")
	}
	f.builder.partition = nil
	f.builder.freeTemporaries()
	f.builder = nil
	return nil
}

func (f *CurrentMeshSkinPartitionBuild) FinishCleanup() error {
	if !f.Pending() {
		return nil
	}
	if f.captureStarted {
		return unsupportedCurrent("Mesh raw cleanup cannot unwind an unfinished helper capture")
	}
	if err := f.builder.finishCleanup(); err != nil {
		return f.stop(err)
	}
	f.builder = nil
	return nil
}
