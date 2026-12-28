// SPDX-License-Identifier: MIT
package nap

func currentControllerRTTIParent(kind string) (string, bool) {
	switch kind {
	case "NiObject":
		return "", true
	case "NiTimeController":
		return "NiObject", true
	case "NiInterpController", "NiBoneLODController", "NiControllerManager", "NiPSysUpdateCtlr", "NiPSysResetOnLoopCtlr", "NiPathController",
		"NiLookAtController", "NiUVController", "NiParticleSystemController", "NiFloatController", "NiD3DController":
		return "NiTimeController", true
	case "NiSingleInterpController", "NiMultiTargetTransformController", "NiGeomMorpherController":
		return "NiInterpController", true
	case "NiFloatInterpController", "NiBoolInterpController", "NiPoint3InterpController", "NiPSysModifierCtlr", "NiTransformController":
		return "NiSingleInterpController", true
	case "NiPSysModifierBoolCtlr", "NiPSysModifierFloatCtlr", "NiPSysEmitterCtlr":
		return "NiPSysModifierCtlr", true
	case "NiVisController":
		return "NiBoolInterpController", true
	case "NiAlphaController", "NiFlipController", "NiTextureTransformController", "NiLightDimmerController":
		return "NiFloatInterpController", true
	case "NiMaterialColorController", "NiLightColorController":
		return "NiPoint3InterpController", true
	case "NiExtraDataController":
		return "NiSingleInterpController", true
	case "NiFloatExtraDataController", "NiFloatsExtraDataController", "NiFloatsExtraDataPoint3Controller", "NiColorExtraDataController":
		return "NiExtraDataController", true
	case "NiPSysModifierActiveCtlr":
		return "NiPSysModifierBoolCtlr", true
	case "NiRollController":
		return "NiFloatController", true
	case "NiD3DTimeSyncController":
		return "NiD3DController", true
	case "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr",
		"NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr",
		"NiPSysAirFieldAirFrictionCtlr", "NiPSysAirFieldInheritVelocityCtlr", "NiPSysAirFieldSpreadCtlr",
		"NiPSysFieldAttenuationCtlr", "NiPSysFieldMagnitudeCtlr", "NiPSysFieldMaxDistanceCtlr", "NiPSysGravityStrengthCtlr",
		"NiPSysInitialRotAngleCtlr", "NiPSysInitialRotAngleVarCtlr", "NiPSysInitialRotSpeedCtlr", "NiPSysInitialRotSpeedVarCtlr":
		return "NiPSysModifierFloatCtlr", true
	}
	return "", false
}

func currentControllerIsKindOf(kind, target string) (bool, error) {
	if kind == "" {
		return false, unsupportedCurrent("CURRENT controller RTTI requires a qualified nonempty runtime class")
	}
	if _, known := currentControllerRTTIParent(target); !known {
		return false, unsupportedCurrent("CURRENT controller RTTI requires qualified target %s", target)
	}
	for kind != "" {
		parent, known := currentControllerRTTIParent(kind)
		if !known {
			return false, unsupportedCurrent("CURRENT controller RTTI requires qualified runtime class %s", kind)
		}
		if kind == target {
			return true, nil
		}
		kind = parent
	}
	return false, nil
}
