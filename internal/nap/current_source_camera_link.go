// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentSourceCameraLink struct {
	stream           *currentSourceStream
	record           *NIFRecordRange
	recordIndex      int
	referenceBase    int
	referenceCursor  int
	countCursor      int
	group            int
	groupCount       uint32
	remaining        uint32
	scene, temporary currentSourceRootReference
	stage            string
	cause            error
}

func (f *currentSourceCameraLink) Error() string {
	if f.cause != nil {
		return fmt.Sprintf("SOURCE Camera retained Link #%d at %s: %v", f.recordIndex, f.stage, f.cause)
	}
	return fmt.Sprintf("SOURCE Camera retains unfinished Link #%d at %s", f.recordIndex, f.stage)
}

func (f *currentSourceCameraLink) Unwrap() error { return f.cause }

func (f *currentSourceCameraLink) refuse(err error) error {
	if f.cause == nil {
		f.cause = err
	}
	return f
}

func (s *currentSourceStream) beginCameraLink(record int) (*currentSourceCameraLink, error) {
	if s == nil || s.closed || record < 0 || record >= len(s.records) {
		return nil, errors.New("SOURCE Camera Link has no live table receiver")
	}
	if s.cameraLink != nil {
		return nil, s.cameraLink
	}
	node := s.records[record].av
	if node == nil || !s.records[record].avOwned || node.record == nil ||
		node.record.Type != "NiCamera" || node.record.Camera == nil {
		return nil, unsupportedCurrent("SOURCE Camera Link lacks its physical receiver or completed Load queues")
	}
	f := &currentSourceCameraLink{
		stream: s, record: node.record, recordIndex: record,
		referenceBase: len(node.record.References), stage: "scene-reference",
	}

	for index, field := range node.record.References {
		if field.Role == "camera-scene" {
			f.referenceBase = index
			break
		}
	}
	s.cameraLink = f
	return f, nil
}

func (s *currentSourceStream) linkCameraRecord(record int) error {
	f, err := s.beginCameraLink(record)
	if err != nil {
		return err
	}
	for f.stage != "complete" {
		if err := f.advance(); err != nil {
			return err
		}
	}
	return nil
}

func (f *currentSourceCameraLink) readReference(role string) (currentSourceRootReference, error) {
	index := f.referenceCursor
	f.referenceCursor++
	at := f.referenceBase + index
	if at < 0 || at >= len(f.record.References) {
		return currentSourceRootReference{}, errors.New("SOURCE Camera Link exhausted its reached reference queue")
	}
	field := f.record.References[at]
	if field.Role != role {
		return currentSourceRootReference{}, fmt.Errorf("SOURCE Camera Link reference %d is %q, want %q", index, field.Role, role)
	}
	return f.stream.sourceRootReference(index, field.Value)
}

func (f *currentSourceCameraLink) finishMember() {
	f.remaining--
	if f.remaining == 0 {
		f.group++
		f.stage = "count"
	} else {
		f.stage = "reference"
	}
}

func (f *currentSourceCameraLink) advance() error {
	if f.cause != nil {
		return f
	}
	if f.stream == nil || f.stream.cameraLink != f {
		return f.refuse(errors.New("SOURCE Camera Link lost its actual call frame"))
	}
	switch f.stage {
	case "scene-reference":
		ref, err := f.readReference("camera-scene")
		if err != nil {
			return f.refuse(err)
		}
		f.scene, f.stage = ref, "scene-retain"
	case "scene-retain":
		if err := f.scene.retain(); err != nil {
			return f.refuse(err)
		}
		f.stage = "count"
	case "count":
		version := f.stream.version
		if f.group >= 3 || (f.group == 1 && version < 0x04010004) ||
			(f.group == 2 && (version < 0x0a000107 || version >= 0x0a00010f)) {
			f.stage = "scene-release"
			return nil
		}
		f.countCursor++
		switch f.group {
		case 0:
			f.groupCount = f.record.Camera.ScreenPolygonCount
		case 1:
			f.groupCount = f.record.Camera.ScreenTextureCount
		case 2:
			f.groupCount = f.record.Camera.LegacyReferenceCount
		}
		f.remaining = f.groupCount
		if f.remaining == 0 {
			f.group++
		} else {
			f.stage = "reference"
		}
	case "reference":
		role := [...]string{"camera-screen-polygon", "camera-screen-texture", "camera-legacy"}[f.group]
		ref, err := f.readReference(fmt.Sprintf("%s[%d]", role, f.groupCount-f.remaining))
		if err != nil {
			return f.refuse(err)
		}
		if f.group == 2 {
			f.finishMember()
			return nil
		}
		f.temporary, f.stage = ref, "retain"
	case "retain":
		if err := f.temporary.retain(); err != nil {
			return f.refuse(err)
		}
		f.stage = "release"
	case "release":
		if err := f.temporary.release(); err != nil {
			return f.refuse(err)
		}
		f.temporary = currentSourceRootReference{}
		f.finishMember()
	case "scene-release":
		if err := f.scene.release(); err != nil {
			return f.refuse(err)
		}
		f.scene = currentSourceRootReference{}
		f.stage = "complete"
		f.stream.cameraLink = nil
	default:
		return f.refuse(errors.New("SOURCE Camera Link has an unknown reached stage"))
	}
	return nil
}
