// SPDX-License-Identifier: MIT
package fxcontract

import (
	"fmt"
	"math"
)

const WaterFrameVersionV2 uint32 = 2

const WaterForwardRDV2 = "forward-clustered-rd"

type WaterPublicationV2 struct {
	Incarnation  uint32
	Ordinal      uint64
	Viewer, Team int32
}

type WaterTargetBindingV2 struct {
	Window, Group, Image, Camera uint64
	ResourceGeneration           uint64
}

type WaterRecordingV2 struct {
	Backend                                string
	Context, Owner, Generation, ScopeToken uint64
}

type WaterProducerWriteV2 struct {
	Recording                  WaterRecordingV2
	CommandOwner, CommandIndex uint64
	Texture, Tracker           uint64
	Mip, Layer                 uint32
}

type WaterCapturePreparedV2 struct {
	Role, Format, Alpha, Selection, Projection string
	Target                                     WaterTargetBindingV2
	Producer                                   *WaterProducerWriteV2
	Width, Height, MipLevels                   uint32
	VisibilityFiltered, WaterExcluded          bool
	WorldToTexture                             [16]float64
}

type WaterPreparedPairV2 struct {
	Version                uint32
	Publication            WaterPublicationV2
	Reflection, Refraction WaterCapturePreparedV2
}

type WaterPreparedExpectedV2 struct {
	Publication    WaterPublicationV2
	Targets        [2]WaterTargetBindingV2
	WorldToTexture [2][16]float64
}

func ValidateWaterPreparedV2(plan WaterPlan, expected WaterPreparedExpectedV2, pair *WaterPreparedPairV2) error {
	if err := validatePlan(plan); err != nil {
		return err
	}
	if plan.Capability == WaterBTS319 {
		if pair != nil {
			return fmt.Errorf("BTS water consumes no prepared scene capture pair")
		}
		return nil
	}
	if pair == nil {
		return fmt.Errorf("full Water v2 has no prepared capture pair")
	}
	if pair.Version != WaterFrameVersionV2 {
		return fmt.Errorf("unsupported Water preparation protocol %d", pair.Version)
	}
	publication := expected.Publication
	if publication.Incarnation == 0 || publication.Ordinal == 0 || publication.Viewer < 0 || publication.Team < 0 ||
		pair.Publication != publication {
		return fmt.Errorf("Water v2 has stale or foreign publication/perspective")
	}
	captures := [...]*WaterCapturePreparedV2{&pair.Reflection, &pair.Refraction}
	for i, capture := range captures {
		role, alpha, selection := CaptureReflection, ReflectionCoverage, ReflectionSelection
		if i == 1 {
			role, alpha, selection = CaptureRefraction, RefractionAlpha, RefractionSelection
		}
		if capture.Role != role || capture.Alpha != alpha || capture.Selection != selection ||
			capture.Format != CaptureRGBA8 || capture.Projection != WaterProjection {
			return fmt.Errorf("Water v2 %s has an unsupported role/color/alpha/selection/projection", role)
		}
		target := expected.Targets[i]
		if target.Window == 0 || target.Group == 0 || target.Image == 0 || target.Camera == 0 ||
			capture.Target != target {
			return fmt.Errorf("Water v2 %s lost its exact native target generation/owner", role)
		}
		if capture.Width != plan.TargetSide || capture.Height != plan.TargetSide || capture.MipLevels != 1 {
			return fmt.Errorf("Water v2 %s dimensions/mips differ from its plan", role)
		}
		if !capture.VisibilityFiltered || !capture.WaterExcluded {
			return fmt.Errorf("Water v2 %s lacks reached visibility filtering/water exclusion", role)
		}
		for _, v := range capture.WorldToTexture {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("Water v2 %s projection is nonfinite", role)
			}
		}
		projection := capture.WorldToTexture
		if projection != expected.WorldToTexture[i] ||
			projection[3] == 0 && projection[7] == 0 && projection[11] == 0 && projection[15] == 0 {
			return fmt.Errorf("Water v2 %s projection differs from its actual camera", role)
		}
		producer := capture.Producer
		if producer == nil || producer.CommandOwner == 0 || producer.Texture == 0 || producer.Tracker == 0 ||
			producer.Mip != 0 || producer.Layer != 0 {
			return fmt.Errorf("Water v2 %s has no reached producer color write/subresource", role)
		}
		recording := producer.Recording
		if recording.Backend != WaterForwardRDV2 || recording.Context == 0 || recording.Owner == 0 ||
			recording.Generation == 0 || recording.ScopeToken == 0 {
			return fmt.Errorf("Water v2 %s has no actual supported recording owner/scope", role)
		}
	}
	a, b := &pair.Reflection, &pair.Refraction
	if a.Target.Window != b.Target.Window || a.Target.ResourceGeneration != b.Target.ResourceGeneration ||
		a.Target.Image == b.Target.Image || a.Target.Group == b.Target.Group || a.Target.Camera == b.Target.Camera {
		return fmt.Errorf("Water v2 needs distinct current targets of the same consuming Window")
	}
	if a.Producer.Recording != b.Producer.Recording {
		return fmt.Errorf("Water v2 producers do not belong to the same existing recording owner")
	}
	if a.Producer.Texture == b.Producer.Texture || a.Producer.Tracker == b.Producer.Tracker {
		return fmt.Errorf("Water v2 reflection/refraction alias the same physical color source")
	}
	return nil
}
