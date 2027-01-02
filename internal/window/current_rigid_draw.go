//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

func (c currentDrawContext) bindCurrentRigidProfileOperands(inputs currentRigidDrawOperands, tree *nap.CurrentTree, shape *nap.RestShape, source string, part *spatialPart, class int32, unit, flag, retainedBase bool, prepareTexture func() error, canonicalSun nap.CurrentEffectProvenance) (cachedTexture, error) {
	if shape != nil && shape.Raster.Flat {
		if c.window == nil || inputs == nil || part == nil || flag || part.currentParticle != nil {
			return cachedTexture{}, &nap.UnsupportedCurrent{Operation: "flat shade requires a physical triangle material"}
		}
		return c.bindFixedMaterial(inputs, shape, source, part, class, unit)
	}

	changed := part != nil && inputs != nil && c.window != nil && !flag && changedVertices(shape, part)
	if part == nil || part.fixed == nil && !changed {
		tex, err := c.bindSpecializedRigidOperands(inputs, tree, shape, source, part, class, unit, flag, retainedBase, prepareTexture, canonicalSun)
		if err == nil || flag || inputs == nil || c.window == nil || !fixedFallback(shape, part, err) {
			return tex, err
		}
		tex, general := c.bindFixedMaterial(inputs, shape, source, part, class, unit)
		if general != nil {
			return tex, errors.Join(err, general)
		}
		return tex, nil
	}
	return c.bindFixedMaterial(inputs, shape, source, part, class, unit)
}

func (c currentDrawContext) bindSpecializedRigidOperands(inputs currentRigidDrawOperands, tree *nap.CurrentTree, shape *nap.RestShape, source string, part *spatialPart, class int32, unit, flag, retainedBase bool, prepareTexture func() error, canonicalSun nap.CurrentEffectProvenance) (tex cachedTexture, err error) {

	skinObservation, _ := inputs.(*nap.CurrentSkinCPUDrawObservation)
	generated, _ := inputs.(*nap.CurrentGeneratedGeometryDrawObservation)
	frozenFlagSkin := skinObservation != nil && flag && !unit && !retainedBase && c.legacyMap != nil && c.sourceClip == nil && part != nil && currentUnitDefaultSkinGeometry(shape, part.currentSkin)
	frozenUnitSkin := skinObservation != nil && unit && !flag && !retainedBase
	skinTree, treeSkin := inputs.(currentSkinTreeOperands)
	clippedUnitSkin := frozenUnitSkin && tree == nil || unit && treeSkin && tree != nil && skinTree.tree == tree && skinTree.pose != nil
	worldContourSkin := skinObservation.IsPlotContour() && c.legacyMap != nil && c.sourceClip == nil &&
		tree == nil && prepareTexture == nil && part != nil && part.currentSkin != nil
	frozenPlotSkin := skinObservation != nil && (c.waterPlot || worldContourSkin) && !unit && !flag && retainedBase
	if inputs == nil || part == nil || shape == nil || (tree == nil && ((retainedBase && !frozenPlotSkin) || (part.currentSkin != nil && !frozenUnitSkin && !frozenPlotSkin && !frozenFlagSkin))) {
		return tex, errors.New("rigid binder lacks its qualified physical operands")
	}
	if c.window == nil {
		return tex, errors.New("CURRENT draw has no Window owner")
	}
	access, err := c.window.drawAccess()
	if err != nil {
		return tex, err
	}
	if h := part.rigidUniforms; h != nil {
		h.unitBase = nil
	}
	if part.displayTarget.owner != nil && part.displayTarget.owner != c.window {
		return tex, errors.New("CURRENT part belongs to another Window")
	}

	defer func() {
		if (retainedBase || prepareTexture != nil) && err != nil && part != nil {
			part.visible = false
			if part.node != nil {
				if c.target.owner != nil && part.displayInstance == 0 {
					return
				}
				hide := scene{w: c.window}
				if part.displayInstance != 0 && hide.objectByID(part.displayInstance) != part.node {
					err = errors.Join(err, hide.err)
					return
				}
				hide.set(part.node, "set_visible", false)
				err = errors.Join(err, hide.err)
			}
		}
	}()
	if err = c.check(); err != nil {
		return tex, err
	}
	if c.space.kind == currentDrawSourceWorld && (flag || unit && c.target.owner == nil) {
		return tex, &nap.UnsupportedCurrent{Operation: "source-world Unit requires its actual target; Flag remains unqualified"}
	}
	if c.waterPlot {
		if c.sourceClip == nil || c.space.kind != currentDrawSourceWorld || c.target.owner != c.window || !c.target.domain || c.target.profile != sourceDisplayMIXTypedADD || unit || flag || tree != nil || prepareTexture != nil ||
			(retainedBase || part.currentSkin != nil) && !frozenPlotSkin {
			return tex, errors.New("Water Plot requires the actual clipped target and immutable default operands")
		}
		switch row := inputs.(type) {
		case *nap.CurrentSkinCPUDrawObservation:
			if !frozenPlotSkin || part.currentSkin == nil {
				return tex, errors.New("Water Plot lost its completed physical Skin stream")
			}
			shader, shaderErr := row.GeometryShader()
			if shaderErr != nil {
				return tex, shaderErr
			}
			if shader != nil {
				return tex, errors.New("Water Plot DefaultSkin changed its actual BC")
			}
		case *nap.CurrentRigidDrawObservation:
			if row == nil || row.IsCommonContour() || row.IsPlotContour() || row.IsProjectedCommonContour() {
				return tex, errors.New("Water Plot changed its SOURCE row")
			}
		case currentContourRigidOperands:
			if !row.IsPlotContour() || row.IsCommonContour() {
				return tex, errors.New("Water Plot changed its Type1 allocation")
			}
		default:
			return tex, errors.New("Water Plot has no reached rigid material")
		}
	} else if c.sourceClip != nil && (!unit || flag || retainedBase || (part.currentSkin != nil && !clippedUnitSkin)) {
		return tex, &nap.UnsupportedCurrent{Operation: "primitive clip requires a rigid or frozen CPU Skin Unit"}
	}
	skin := part.currentSkin
	privateRig := c.privateModel != nil && c.space.kind == currentDrawSourceWorld && c.legacyMap == nil && c.sourceClip == nil && tree != nil
	if skin != nil && !frozenFlagSkin && (flag || unit == retainedBase) {
		return tex, &nap.UnsupportedCurrent{Operation: "CPU Skin requires its qualified ordinary BASE or Unit material receiver"}
	}
	var prepared spatialPart
	var code string
	var oneOne *sourceDisplayOrdinaryOneOneEmission
	var physicalBase, treeEmission, generatedNoNormal, deferStreams bool
	var unitBase *nap.NIFTextureDescriptorRaw
	var ordinaryTextureBinding *UnitOrdinaryTextureBinding
	var slot int
	var plotLightBank, detachedPlot bool
	var unitLight nap.CurrentBoundLight
	var unitExtra []nap.CurrentBoundLight
	var retainedLight nap.CurrentBoundLight
	var skinEnvironment bool
	var unitLightless currentRigidLightlessObservation
	var layers *currentBaseLayers
	previousSun := c.packetSun.take()
	var packetEmission currentOrdinaryEmission
	var ordinaryLight0Color currentLight0ColorPolicy
	var lightTracked bool
	scoped := c.space.kind == currentDrawSourceWorld && prepareTexture == nil && c.sourceMaterial != (nap.CurrentSourceDrawMaterial{})
	scopedSkin := scoped && c.legacyMap == nil
	renderLayer := c.rigidLayer(unit, flag)
	root := c.parent
	if unit {
		root = c.unitParent
		unitLight, unitExtra, unitLightless, err = currentUnitLightBank(inputs)
		if err != nil {
			return cachedTexture{}, err
		}
	}
	skinGlow := skin != nil && !flag && (unit || privateRig && scopedSkin && retainedBase) && currentSkinGlowReader(shape)
	ordinaryGlow := !unit && !flag && hasSpatialGlow(shape) && !skinGlow
	if ordinaryGlow && skin != nil {
		return tex, unboundCurrentOrdinaryGlow("requires its physical rigid NULL B8 receiver")
	}
	immutableCandidate := skin == nil && !unit && !flag && !retainedBase && tree == nil && currentImmutableOrdinaryBaseCandidate(inputs, shape)

	immutableReplace := immutableCandidate && shape.Texturing != nil && shape.Texturing.ApplyMode == 0
	retainedReplace := retainedBase && skin == nil && !unit && !flag && !ordinaryGlow && shape.Texturing != nil && shape.Texturing.ApplyMode == 0

	unitSpecular := unit && skin == nil && !unitLightless.complete && !currentRigidSpecularQualified(shape)
	unitSkinSpecular := unit && skin != nil && !unitLightless.complete && shape.Shader == "" && !currentRigidSpecularQualified(shape)
	skinSpecular := retainedBase && skin != nil && !unit && !flag && !currentRigidSpecularQualified(shape)
	positiveSpecular := skin == nil && !unit && !flag && !ordinaryGlow && !immutableReplace && !retainedReplace && shape.Specular != nil && shape.Specular.Flags&1 != 0 && !currentRigidSpecularQualified(shape)
	contourInputs, contour := inputs.(currentContourRigidOperands)
	contourDefault := contour && skin == nil && !unit && !flag && !retainedBase && !ordinaryGlow && !positiveSpecular
	plotEnvironment := false
	if contourDefault && contourInputs.IsPlotContour() && !contourInputs.IsCommonContour() {

		captured, _ := contourInputs.Environment()
		plotEnvironment = captured != nil
	}
	contourBase := contourDefault && !plotEnvironment
	var baseTarget spatialTargetBorrow
	forwardGlow := false
	if ordinaryGlow || contour && !contourBase && !plotEnvironment {
		actual, observeErr := access.rendererIdentity()
		if observeErr != nil {
			return tex, observeErr
		}
		if actual.Backend == RendererForwardPlus {
			if !ordinaryGlow {
				return tex, &nap.UnsupportedCurrent{Operation: "Forward contour Type1 specular requires its qualified physical receiver"}
			}

			forwardGlow = true
		}
	}
	var environment *nap.CurrentEffectObservation
	privateGlow := ordinaryGlow && privateRig && scoped && retainedBase
	if positiveSpecular || privateGlow {

		environment, err = inputs.Environment()
		if err != nil {
			return cachedTexture{}, err
		}
	}
	glowBase := privateGlow && environment == nil
	glowEmission := ordinaryGlow && currentOrdinaryLightlessProgram(shape)
	glowSecondary := glowBase && !glowEmission && !currentRigidSpecularQualified(shape)
	compiler := c.window.unitShaderCompiler()
	var flagBase *nap.CurrentSourceTextureObservation
	if flag {
		flagBase, err = currentFlagRigidSourceStream(skin, shape)
		if err != nil {
			return cachedTexture{}, err
		}
		var lightless currentRigidLightlessObservation
		if shape.Texturing.ApplyMode != 0 {
			lightless, err = observeCurrentRigidLightlessOperands(inputs)
			if err != nil {
				return cachedTexture{}, err
			}
		}
		code, slot, err = compiler.currentFlagRigidShaderStream(skin, shape, &prepared, c.space.extent.X, c.space.extent.Y, lightless)
		if err == nil && skin != nil {
			prepared.normalSource = skin.normalInput
		}
	} else if unit && tree != nil && skin == nil && currentOrdinaryLightlessProgram(shape) && currentSingleBaseReader(shape) {

		code, slot, err = currentUnitEmissionBase(inputs, shape, &prepared, c.space.extent.X, c.space.extent.Y, unitLight, unitExtra, unitLightless)
		physicalBase, treeEmission = true, true
	} else if unitSkinSpecular {
		if environment, err = inputs.Environment(); err == nil && environment != nil {
			err = unboundCurrentSpecular("Unit Skin secondary has no single prepared BASE pass")
		}
		if err == nil {
			err = currentOrdinarySpecularState(c.window.OrdinaryLightingState())
		}
		if err == nil {
			code, slot, err = c.window.shaderText.selectUnitSkinSpecularShader(shape, &prepared, skin, c.space.extent.X, c.space.extent.Y)
			prepared.currentSkin, prepared.normalSource = skin, skin.normalInput
		}
	} else if unit && !unitSpecular {
		if unitLightless.complete {
			code, slot, err = compiler.currentUnitRigidLightlessShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, unitLightless)
		} else if c.displayProfile == sourceDisplayMIXTypedADD && sourceDisplayOrdinaryOneOneCandidate(shape) {
			baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
			if err == nil {
				var emission sourceDisplayOrdinaryOneOneEmission
				prepared.currentSkin = skin
				emission, slot, err = emitSourceDisplayOrdinaryOneOneForTarget(baseTarget, shape, &prepared, c.space.extent.X, c.space.extent.Y, true)
				code, oneOne = emission.code, &emission
			}
		} else if skin == nil && currentUnitEmptyMaps(shape) {
			deferStreams = silvestris.X2() && part.mesh != nil
			code, slot, err = compiler.selectRetainedRigidBaseShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, deferStreams, nil)
		} else {
			deferStreams = silvestris.X2() && part.mesh != nil
			code, slot, err = c.window.shaderText.selectUnitDefaultShader(shape, &prepared, skin, c.space.extent.X, c.space.extent.Y, deferStreams)

			if _, rigidPacket := inputs.(*nap.CurrentRigidDrawObservation); err == nil && silvestris.X2() && (rigidPacket || frozenUnitSkin) {
				unitBase = &shape.Texturing.Textures[0]
			}
		}
		if err == nil && skin != nil {

			prepared.normalSource = skin.normalInput
		}
	} else if ordinaryGlow {

		slot, err = currentGlowSource(shape, glowBase)
	} else if positiveSpecular || unitSpecular {
		if !unit && environment == nil && privateRig && scoped && hasSpatialMap(shape, 6) && c.displayProfile == sourceDisplayMIXTypedADD {
			if _, err = currentSelectedDecalProgram(shape, &prepared, nil, true); err == nil {
				code, slot, err = currentRigidPrimaryShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, true)
			}
			if err == nil {
				err = currentOrdinarySpecularState(c.window.OrdinaryLightingState())
				prepared.currentLight.specularProgram = true
			}
		} else if environment == nil {
			code, slot, err = currentOrdinarySpecularShader(shape, &prepared, c.space.extent.X, c.space.extent.Y)
			if err == nil {
				err = currentOrdinarySpecularState(c.window.OrdinaryLightingState())
			}
		} else {
			code, slot, err = currentOrdinarySpecularEnvironmentShader(shape, &prepared, c.space.extent.X, c.space.extent.Y)
			if err == nil {
				err = currentOrdinarySpecularEnvironmentState(c.window.OrdinaryLightingState())
			}
		}
	} else if contourBase {

		slot, err = currentRetainedRigidBaseSource(shape)
		if err == nil && slot != 0 {
			err = &nap.UnsupportedCurrent{Operation: "contour Type1 physical BASE requires its enabled Map0"}
		}
		if err == nil {
			_, _, err = currentSpatialUVRows(shape.Texturing.Textures[slot])
		}
	} else if retainedReplace {
		slot, err = currentRetainedReplaceMap(shape)
	} else if retainedBase {

		if skin != nil {

			err = currentOrdinarySkinPrimary(shape)
			if err == nil && shape.Raster.Vertex.Vertex != 0 && !currentSkinVertexDiffuse(shape, skin) {
				err = &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin MCS2 lacks its completed COLOR0 stream"}
			}
		}
		if err == nil && !skinSpecular && (c.legacyMap != nil || c.waterPlot || privateRig) {
			code, slot, err = c.window.shaderText.selectRetainedDecal(shape, &prepared, skin, c.space.extent.X, c.space.extent.Y)
		}
		if err == nil && skin == nil && prepared.currentDecals == nil {
			detachedPlot = c.legacyMap != nil && tree != nil && prepareTexture != nil && !unit && !flag
			if (scoped && privateRig || detachedPlot) && (hasSpatialMap(shape, 1) || hasSpatialMap(shape, 2)) {
				layers = new(currentBaseLayers)
			}
			slot, err = currentRigidBaseMap(shape, scoped || detachedPlot, layers.profile())
		}
		if err == nil && part.mesh != nil && part.currentLight != nil &&
			part.currentLight.vertexDiffuse != (shape.Raster.Vertex.Vertex == 2) {
			err = &nap.UnsupportedCurrent{Operation: "retained primary material source changed its NORMAL/COLOR0 layout"}
		}
	} else if immutableCandidate {
		row := inputs.(currentImmutableOrdinaryBaseOperands)
		if err = row.GeometryBorrow().Admit(); err != nil {
			return tex, err
		}
		data, dataErr := row.DataBorrow()
		if dataErr != nil {
			return tex, dataErr
		}
		if err = data.Admit(); err != nil {
			return tex, err
		}

		requiresColor := currentLight0ColorCandidate(shape)
		if requiresColor && generated == nil && c.sourceFrame == nil && c.legacyMap != nil && c.window != nil &&
			c.legacyMap.window == c.window && c.legacyMap.units != nil && c.parent != nil && c.parent == c.legacyMap.units.port &&
			c.space.kind == currentDrawMap && !c.waterPlot && c.sourceClip == nil && c.target.owner == nil {
			proof, e := observeCurrentRigidLightlessOperands(inputs)
			if e != nil {
				return tex, e
			}
			ordinaryLight0Color, err = invariantLight0Color(shape, proof)
		} else {
			var lightObservation nap.CurrentLightBindObservation
			lightObservation, lightTracked, err = c.bindCurrentOrdinaryLight(inputs, shape, requiresColor)
			if err != nil {
				return tex, err
			}
			if requiresColor {
				if !lightTracked {
					return tex, &nap.UnsupportedCurrent{Operation: "ordinary Light0/COLOR0 has no completed physical owner bind"}
				}
				ordinaryLight0Color, err = selectCurrentLight0ColorPolicy(shape, lightObservation, c.window.OrdinaryLightingState())
			} else {
				if c.packetSun != nil && !lightTracked && generated == nil {
					packetEmission, err = observePacketEmission(inputs, shape, canonicalSun, previousSun)
				} else {
					packetEmission.empty, err = observeCurrentOrdinaryLightless(inputs, shape)
				}
			}
		}
		if err != nil {
			return tex, err
		}
		physicalBase = true
		if rigid, ok := row.(*nap.CurrentRigidDrawObservation); ok {
			if input, captured := rigid.OrdinaryBaseSampler(); captured {
				if shape.Texturing == nil || len(shape.Texturing.Textures) == 0 || !shape.Texturing.Textures[0].Enabled {
					return tex, errors.New("ordinary packet sampler lost its physical Map0")
				}
				prepared.currentSampler, err = currentObservedBaseSampler(input, shape.Texturing.Textures[0])
				if err != nil {
					return tex, err
				}
			}
		}
		v := shape.Raster.Vertex
		generatedNoNormal = generated != nil && v != nil && (v.Light == 0 && v.Vertex == 1 || v.Light == 1 && v.Vertex == 0) && !shape.Data.HasNormals && len(shape.Data.Normals) == 0 && shape.Texturing != nil && shape.Texturing.ApplyMode == 2
		if generatedNoNormal {
			code, slot, err = generatedNoNormalShader(shape, c.space.extent.X, c.space.extent.Y)
		} else if ordinaryLight0Color.valid {
			code, slot, err = currentImmutableOrdinaryBaseShaderWithLight0Color(shape, &prepared, c.space.extent.X, c.space.extent.Y, prepared.observedBaseSampler(), ordinaryLight0Color)
		} else if generated == nil && c.displayProfile == sourceDisplayMIXTypedADD && sourceDisplayOrdinaryOneOneCandidate(shape) {

			baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
			if err == nil {
				var emission sourceDisplayOrdinaryOneOneEmission
				emission, slot, err = emitSourceDisplayImmutableOneOneForTarget(baseTarget, shape, &prepared, c.space.extent.X, c.space.extent.Y, packetEmission.empty)
				if err == nil {
					code, oneOne = emission.code, &emission
				}
			}
		} else {
			code, slot, err = compiler.immutableOrdinaryBaseShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, prepared.observedBaseSampler(), packetEmission, currentLight0ColorPolicy{})
		}
	} else if tree != nil && skin == nil && currentOrdinaryLightlessProgram(shape) {
		code, slot, err = currentTreeEmissionBase(inputs, shape, &prepared, c.space.extent.X, c.space.extent.Y, canonicalSun)
		physicalBase, treeEmission = true, true
	} else {
		code, slot, err = currentOrdinaryRigidProgram(shape, &prepared, c.space.extent.X, c.space.extent.Y)
	}
	if err != nil {
		c.recordRigidMaterialPartial(shape, err)
		return cachedTexture{}, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary rigid material: " + err.Error()}}
	}
	if slot > 0 {
		return cachedTexture{}, &nap.UnsupportedCurrent{Operation: "ordinary rigid material cannot borrow a Unit team-color binding"}
	}

	var pointOwner *nap.CurrentTree
	if !unit && !flag && !retainedReplace && (skin == nil || privateRig) && (!ordinaryGlow || glowBase) && !physicalBase &&
		(!positiveSpecular || privateRig) && (contourBase || retainedBase || prepared.currentLight != nil) && (canonicalSun.IsNull() || privateRig) {
		scope, e := inputs.LightScope()
		if e != nil {
			return tex, e
		}
		if scope == nap.CurrentLightsPresent {
			if privateRig {
				var points bool
				unitLight, unitExtra, points, err = privateModelLights(inputs, canonicalSun)
				if points {
					pointOwner = tree
				}
			} else {
				unitLight, unitExtra, unitLightless, err = currentUnitLightBank(inputs)
			}
			if err != nil {
				return tex, err
			}
			if unitLightless.complete {
				return tex, &nap.UnsupportedCurrent{Operation: "Plot light bank unexpectedly empty"}
			}
			plotLightBank = true
		}
	}
	projected, err := inputs.ProjectedEffects()
	if err != nil {
		return tex, err
	}
	if len(projected) > 1 {
		return tex, &nap.UnsupportedCurrent{Operation: "ordinary second projected texture needs its source multipass/material receiver"}
	}
	retainedDecal := retainedBase && prepared.currentDecals != nil && !positiveSpecular
	if !positiveSpecular && !privateGlow {
		if retainedBase && skin != nil && !retainedDecal {
			slot, environment, err = currentOrdinarySkinMaterialSource(shape, inputs, scopedSkin)
			skinEnvironment = environment != nil
		} else {
			environment, err = inputs.Environment()
		}
		if err != nil {
			return tex, err
		}
	}
	if packetEmission.primary != nil {
		if environment != nil || slot != 0 || oneOne != nil {
			return tex, &nap.UnsupportedCurrent{Operation: "directional LIGHT0 requires its physical BASE without ENV or a second pass"}
		}
		if err := admitOrdinaryProjectedEffects(projected); err != nil {
			return tex, err
		}
		caps, e := c.window.ObserveSourceDeviceCapabilities()
		if e != nil {
			return tex, e
		}
		if e = caps.Validate(); e != nil {
			return tex, e
		}

		readers := uint32(1 + len(projected))
		if caps.MaxTextureBlendStages < readers || caps.MaxSimultaneousTextures < readers {
			return tex, &nap.UnsupportedCurrent{Operation: "directional LIGHT0 requires a separate projected pass"}
		}
	}
	if (generatedNoNormal || treeEmission || packetEmission.empty.complete || ordinaryLight0Color.valid) && (environment != nil || len(projected) != 0) {
		return tex, &nap.UnsupportedCurrent{Operation: "ordinary lightless material requires its single BASE without ENV/projected passes"}
	}
	if unit {
		if err := unitLightless.checkUnitEnvironment(environment); err != nil {
			return tex, err
		}
	}
	foldBaseENV := (unit || (scoped && privateRig && retainedBase && !retainedReplace && slot == 0)) && skin == nil && environment != nil && prepared.currentDecals == nil && len(projected) == 0 && currentSingleBaseReader(shape) && !spatialWeightedOutput(shape) && oneOne == nil
	if (unit || retainedDecal) && !foldBaseENV {
		if skin != nil && environment != nil && len(projected) == 0 {
			if err := currentSkinEnvironmentChainBinding(c.window, shape, skin, prepared.currentDecals); err != nil {
				return tex, err
			}
			prepared.currentSkin = skin
			skinEnvironment = true
		} else if err := currentUnitRigidEnvironmentScope(shape, prepared.currentDecals, environment, projected); err != nil {
			return tex, err
		}
	}
	if flag && environment != nil {
		return tex, unboundCurrentFlagRigid("reached ENV needs its physical Flag material receiver")
	}

	clipSkinENV := c.waterPlot && frozenPlotSkin && skinEnvironment
	if c.waterPlot {
		baseOnly := environment == nil && (contourBase || physicalBase || frozenPlotSkin)
		if !retainedDecal && (prepared.currentDecals != nil || !(baseOnly || clipSkinENV || ordinaryGlow)) {
			return tex, &nap.UnsupportedCurrent{Operation: "Water Plot lacks a clipped material program"}
		}
	}

	if c.sourceClip != nil && !c.waterPlot && (environment != nil || (!clippedUnitSkin && prepared.currentDecals == nil && len(projected) != 0)) {
		return tex, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("primitive-clipped Unit requires its qualified material passes (source=%q object=%d name=%q skin=%t ENV=%t folded=%t decal=%t projected=%d)", source, shape.Object, shape.Name, skin != nil, environment != nil, foldBaseENV, prepared.currentDecals != nil, len(projected))}
	}
	var physicalEnvironment *currentEnvironmentPass
	var physicalDecals *currentDecalChain
	var glowTexture cachedTexture
	var pool *GeometryResidency
	var glowEnvironment *currentOrdinaryGlowEnvironment
	if retainedBase && !ordinaryGlow {
		if plotLightBank {
			retainedLight = unitLight
		} else if !retainedReplace {
			retainedLight, err = currentOrdinarySunOperands(inputs, canonicalSun)
			if err != nil {
				return tex, err
			}
			if err = retainedLight.Admit(); err != nil {
				return tex, err
			}
			primary := currentRigidLight{}
			if _, err = primary.fixedFunctionBoundLight(retainedLight); err != nil {
				return tex, err
			}
		}
	}
	if skinSpecular {
		if (!privateRig && (retainedLight.Kind != nap.DynamicDirectionalLight || len(unitExtra) != 0)) ||
			len(projected) != 0 || environment != nil || c.sourceClip != nil {
			return tex, unboundCurrentSpecular("CPU Skin requires qualified lighting and one BASE pass")
		}
		if err = currentOrdinarySpecularState(c.window.OrdinaryLightingState()); err != nil {
			return tex, err
		}
	}
	if ordinaryGlow {

		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		glowEnvironment, err = prepareCurrentOrdinaryGlowEnvironment(pool, environment)
		if err != nil {
			return tex, err
		}
		if err = admitOrdinaryProjectedEffects(projected); err != nil {
			return tex, err
		}
		if row, ok := inputs.(*nap.CurrentRigidDrawObservation); ok && glowEnvironment == nil {
			if err = preparePacketGlowReaders(row, shape, &prepared); err != nil {
				return tex, err
			}
		}
		if forwardGlow || glowEnvironment != nil {
			allowAlphaAdd := forwardGlow && glowEnvironment == nil && c.displayProfile == sourceDisplayMIXTypedADD
			if err = checkCurrentGlowPass(shape, glowBase, allowAlphaAdd, &prepared); err != nil {
				return tex, err
			}
		}
		caps, observeErr := c.window.ObserveSourceDeviceCapabilities()
		if observeErr != nil {
			return tex, observeErr
		}
		lighting := c.window.OrdinaryLightingState()
		if err = currentOrdinaryGlowState(caps, lighting, len(projected) != 0); err != nil {
			return tex, err
		}
		if err = currentGlowSpecularSource(shape, lighting); err != nil {
			return tex, err
		}
		readers := uint32(2 + len(projected))
		if glowEnvironment != nil {
			readers++
			if caps.MaxTextureBlendStages < readers || caps.MaxSimultaneousTextures < readers {
				return tex, unboundCurrentOrdinaryGlow("ENV/GLOW source budgets require a separate pass and BASE alpha-tail")
			}
		}

		for sampler := uint32(0); sampler < readers; sampler++ {
			if err = c.window.requireCurrentSamplerSRGB(sampler, 0); err != nil {
				return tex, err
			}
		}
		if glowSecondary {
			if err = currentOrdinarySpecularState(lighting); err != nil {
				return tex, err
			}
		}
		if glowEmission {

			if _, packet := inputs.(*nap.CurrentRigidDrawObservation); !packet || plotLightBank || environment != nil {
				return tex, unboundCurrentOrdinaryGlow("LIGHT0 needs an ordinary packet without ENV or Plot lights")
			}
			packetEmission, err = observePacketEmission(inputs, shape, canonicalSun, previousSun)
			if err != nil {
				return tex, err
			}
			if !packetEmission.valid() {
				return tex, unboundCurrentOrdinaryGlow("unresolved LIGHT0 primary")
			}
		} else {
			if plotLightBank {
				retainedLight = unitLight
			} else {
				retainedLight, err = currentOrdinarySunOperands(inputs, canonicalSun)
				if err != nil {
					return tex, err
				}
				if err = retainedLight.Admit(); err != nil {
					return tex, err
				}
			}

			light := currentRigidLight{specularProgram: true}
			if _, err = light.fixedFunctionBoundLight(retainedLight); err != nil {
				return tex, err
			}
		}
		if pool == nil {
			pool, err = access.sharedGeometry()
			if err != nil {
				return tex, err
			}
		}
		tex, glowTexture, err = prepareCurrentOrdinaryGlowTextures(pool, shape)
		if err != nil {
			return tex, err
		}
		if retainedBase {
			if err = c.prepareRetainedBase(shape, &prepared, slot, prepareTexture, worldContourSkin); err != nil {
				return tex, err
			}
		}
		code, slot, err = compiler.currentGlowShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, glowBase)
		if err != nil {
			return tex, err
		}
		if glowEnvironment != nil {
			code, err = currentOrdinaryGlowEnvironmentCode(code, glowEnvironment)
			if err != nil {
				return tex, err
			}
		}
		if forwardGlow {

			baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
			if err != nil {
				return tex, err
			}
		}

		code = spatialMips(code, glowTexture, 2, "glow_tex", "glow_tex", spatialSamplerWrap(shape.Texturing.Textures[4].Clamp))
		code, err = prepared.spatialBaseMipShader(code, tex, &shape.Texturing.Textures[slot])
		if err != nil {
			return tex, err
		}
		if err = c.window.checkSpatialMaterialBudget(code); err != nil {
			return tex, err
		}
	} else if contourBase {
		if environment != nil || prepared.currentDecals != nil {
			return tex, &nap.UnsupportedCurrent{Operation: "contour Type1 BASE reached an unqualified ENV/DECAL profile"}
		}
		baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
		if err != nil {
			return tex, err
		}
		additive := baseTarget.domain && sourceDisplayOrdinaryOneOneCandidate(shape)
		if baseTarget.domain && !additive {
			mode, _, blendErr := spatialBlend(shape.Alpha)
			if blendErr != nil {
				return tex, blendErr
			}
			if mode != "blend_mix" && !spatialWeightedOutput(shape) {
				return tex, &nap.UnsupportedCurrent{Operation: "Forward contour Type1 BASE requires MIX or an additive blend"}
			}
		}
		caps, observeErr := c.window.ObserveSourceDeviceCapabilities()
		if observeErr != nil {
			return tex, observeErr
		}
		if err = caps.Validate(); err != nil {
			return tex, err
		}
		readers := uint32(1 + len(projected))
		if caps.MaxTextureBlendStages < readers || caps.MaxSimultaneousTextures < readers {
			return tex, &nap.UnsupportedCurrent{Operation: "contour Type1 BASE lacks its source texture stage budget"}
		}
		lighting := c.window.OrdinaryLightingState()
		if !lighting.Observed || !lighting.DeviceFogObserved || lighting.DeviceFogEnabled ||
			(shape.Raster.Vertex.Vertex == 2 && !lighting.ColorVertex) {
			return tex, &nap.UnsupportedCurrent{Operation: "contour Type1 BASE requires observed primary state and device fog off"}
		}
		for sampler := uint32(0); sampler < readers; sampler++ {
			if err = c.window.requireCurrentSamplerSRGB(sampler, 0); err != nil {
				return tex, err
			}
		}
		if plotLightBank {
			retainedLight = unitLight
		} else {
			retainedLight, err = currentOrdinarySunOperands(inputs, canonicalSun)
			if err != nil {
				return tex, err
			}
		}
		if err = retainedLight.Admit(); err != nil {
			return tex, err
		}
		primary := currentRigidLight{}
		if _, err = primary.fixedFunctionBoundLight(retainedLight); err != nil {
			return tex, err
		}
		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		base, known, sourceErr := shape.Texturing.Textures[slot].ObserveCurrentSourceTexture()
		if sourceErr != nil {
			return tex, sourceErr
		}
		if !known || base == nil {
			return tex, &nap.UnsupportedCurrent{Operation: "contour Type1 BASE lacks its non-NULL physical SourceTexture"}
		}
		tex, err = currentOrdinaryEnvironmentTexture(pool, base)
		if err != nil {
			return tex, err
		}

		if additive {
			var emission sourceDisplayOrdinaryOneOneEmission
			emission, slot, err = emitSourceDisplayOrdinaryOneOneInputs(baseTarget, shape, &prepared, c.space.extent.X, c.space.extent.Y, oneOneContour, nil)
			if err == nil {
				emission, err = emission.finalizeSource(shape, &prepared, tex, c.sourceClip)
				code, oneOne = emission.code, &emission
			}
		} else {
			code, slot, err = currentRigidPrimaryShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, true)
			if err == nil {
				code, err = currentRetainedBaseOutput(code, shape.Alpha, true)
			}
			if err == nil {
				code = mipShader(code, tex, int(shape.Texturing.Textures[slot].Filter))
			}
		}
		if err != nil {
			return tex, err
		}
		if err = c.window.checkSpatialMaterialBudget(code); err != nil {
			return tex, err
		}
	} else if retainedBase && !retainedDecal && !positiveSpecular {
		if (environment != nil && !skinEnvironment && !foldBaseENV) || prepared.currentDecals != nil || unit || flag {
			return tex, &nap.UnsupportedCurrent{Operation: "ordinary retained BASE changed its selected material/effect profile"}
		}
		actual, err := access.rendererIdentity()
		if err != nil {
			return tex, err
		}
		retainedOneOne := false
		if skinEnvironment {
			if environment == nil {
				return tex, unboundCurrentEnvironment("CPU Skin GLOSS has no reached ENV observation")
			}
			if err = currentSkinEnvironmentBinding(c.window, shape, skin); err != nil {
				return tex, err
			}
			if actual.Backend == RendererForwardPlus {
				baseTarget, err = c.environmentTarget()
			} else {
				err = currentOrdinaryEnvironmentBackend(actual)
			}
		} else if actual.Backend == RendererForwardPlus && skin == nil {

			if !retainedReplace && sourceDisplayOrdinaryOneOneCandidate(shape) {
				if _, _, err = sourceDisplayOrdinaryOneOneShape(shape); err != nil {
					return tex, err
				}
				retainedOneOne = true
			} else {
				mode, _, blendErr := spatialBlend(shape.Alpha)
				if blendErr != nil {
					return tex, blendErr
				}
				weighted := spatialWeightedOutput(shape) && !retainedReplace

				if (slot != 0 && slot != -1) || (mode != "blend_mix" && !weighted) {
					return tex, &nap.UnsupportedCurrent{Operation: "Forward retained rigid primary requires NULL or Map0 with MIX or source-factor output"}
				}

				plotOwner := tree != nil && prepareTexture != nil && !unit && !flag
				snapshot := c.waterPlot && c.space.kind == currentDrawSourceWorld && prepareTexture == nil
				if slot == 0 && shape.Texturing.Textures[slot].HasTransform && !plotOwner && !snapshot &&
					(c.space.kind != currentDrawSourceWorld || prepareTexture != nil ||
						c.sourceMaterial == (nap.CurrentSourceDrawMaterial{}) || c.target.owner != c.window ||
						!c.target.domain || c.target.profile != sourceDisplayMIXTypedADD) {
					return tex, &nap.UnsupportedCurrent{Operation: "Forward retained rigid BASE transform requires the live SOURCE Map0 owner and target"}
				}
			}
			baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
		} else if actual.Backend == RendererForwardPlus && skin != nil &&
			(c.legacyMap != nil || c.space.kind == currentDrawSourceWorld && prepareTexture == nil) {

			baseTarget, err = c.forwardSkinBaseTarget(shape, skin, slot)
			retainedOneOne = sourceDisplayOrdinaryOneOneCandidate(shape)
		} else {
			err = currentOrdinaryEnvironmentBackend(actual)
		}
		if err != nil {
			return tex, err
		}
		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		if slot >= 0 {
			base, known, err := shape.Texturing.Textures[slot].ObserveCurrentSourceTexture()
			if err != nil {
				return tex, err
			}
			if !known || base == nil {
				return tex, &nap.UnsupportedCurrent{Operation: "ordinary retained BASE lacks its non-NULL physical SourceTexture"}
			}
			tex, err = currentOrdinaryEnvironmentTexture(pool, base)
			if err != nil {
				return tex, err
			}
		}
		if layers != nil || detachedPlot && slot == 0 {
			if layers != nil && (retainedOneOne || len(projected) != 0) {
				return tex, &nap.UnsupportedCurrent{Operation: "retained BASE layers require their single primary pass"}
			}
			err = c.prepareRigidBaseSamplers(pool, shape, &prepared, prepareTexture, layers)
		} else {
			err = c.prepareRetainedBase(shape, &prepared, slot, prepareTexture, worldContourSkin)
		}
		if err != nil {
			return tex, err
		}
		if retainedOneOne {

			prepared.currentSkin = skin
			var emission sourceDisplayOrdinaryOneOneEmission
			emission, slot, err = emitSourceDisplayOrdinaryOneOneForTarget(baseTarget, shape, &prepared, c.space.extent.X, c.space.extent.Y, true)
			if err == nil {
				code, oneOne = emission.code, &emission
				if skin != nil {
					prepared.normalSource = skin.normalInput
				}
			}
		} else if skin != nil {

			if skinEnvironment {
				_, _, err = currentSkinEnvironmentShape(shape)
				slot = 0
			} else {
				slot, err = currentOrdinarySkinBaseMaterialSource(shape, scopedSkin && prepared.currentSampler.observed)
			}
			if err == nil {
				code, err = c.window.shaderText.currentOrdinaryBaseMaterialProgram(shape, &prepared, c.space.extent.X, c.space.extent.Y, slot)
			}
			if err == nil && skinSpecular {
				code, err = currentSkinSpecularOutput(code, &prepared)
			}
			prepared.currentSkin = skin
			prepared.normalSource = skin.normalInput
		} else if retainedReplace {
			if _, err = currentRetainedReplaceMap(shape); err != nil {
				return tex, err
			}
			var sampler *CurrentOrdinarySampler
			if prepared.currentSampler.observed {
				sampler = &prepared.currentSampler
			}
			code, slot, err = currentImmutableOrdinaryBaseShaderWithSampler(shape, &prepared, c.space.extent.X, c.space.extent.Y, sampler)
		} else {
			deferStreams = silvestris.X2() && part.mesh != nil
			code, slot, err = c.window.shaderText.selectRetainedRigidBaseShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, deferStreams, layers)
		}
		if err != nil {
			return tex, err
		}
		if prepared.currentSampler.observed && !retainedOneOne {
			if slot != 0 {
				return tex, errors.New("retained BASE sampler has no selected Map0")
			}
			code, err = prepared.spatialBaseMipShader(code, tex, &shape.Texturing.Textures[slot])
			if err != nil {
				return tex, err
			}
			if err = c.window.checkSpatialMaterialBudget(code); err != nil {
				return tex, err
			}
		}
		if retainedReplace {

			code, err = prepared.spatialBaseMipShader(code, tex, &shape.Texturing.Textures[slot])
			if err != nil {
				return tex, err
			}
			if err = c.window.checkSpatialMaterialBudget(code); err != nil {
				return tex, err
			}
		} else if slot >= 0 {

			prepared.mapping = &spatialUV{slot: slot, retained: true}
		}
		if skinEnvironment {
			physicalEnvironment, tex, err = c.prepareSkinEnvironment(pool, shape, &prepared, environment, baseTarget)
			if err != nil {
				return tex, err
			}
			prepared.currentEnvironment = physicalEnvironment
		}
	} else if flag {

		baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
		if err != nil {
			return tex, err
		}
		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		tex, err = currentOrdinaryEnvironmentTexture(pool, flagBase)
		if err != nil {
			return tex, err
		}
	} else if unit || retainedDecal {
		actual, err := access.rendererIdentity()
		if err != nil {
			return tex, err
		}
		if actual.Backend == RendererForwardPlus {

			baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
		} else {
			err = currentOrdinaryEnvironmentBackend(actual)
		}
		if err != nil {
			return tex, err
		}
		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		if prepared.currentDecals != nil {

			if baseTarget.domain {
				physicalDecals, tex, err = c.window.prepareCurrentSourceDisplayDecals(pool, shape, &prepared, skin,
					c.space.extent.X, c.space.extent.Y, baseTarget)
			} else {
				physicalDecals, tex, err = prepareCurrentDefaultDecals(pool, actual, shape, &prepared, skin, c.space.extent.X, c.space.extent.Y)
			}
			if err != nil {
				return tex, err
			}
		} else if slot >= 0 {
			var base *nap.CurrentSourceTextureObservation
			if unitSpecular {
				base, err = currentOrdinarySpecularSource(shape)
			} else if unitSkinSpecular {
				base, err = currentSkinSpecularSource(shape)
			} else if treeEmission {
				base, err = currentUnitBaseSource(shape, nil)
			} else if unitBase != nil {
				base, err = currentUnitAdmittedBase(unitBase)
			} else {
				base, err = currentUnitDefaultSource(shape, skin)
			}
			if err != nil {
				return tex, err
			}
			tex, err = currentOrdinaryEnvironmentTexture(pool, base)
			if err != nil {
				return tex, err
			}
		}
		if !foldBaseENV && environment != nil {

			if skinEnvironment {
				physicalEnvironment, tex, err = c.prepareSkinEnvironment(pool, shape, &prepared, environment, baseTarget)
			} else if baseTarget.domain {

				physicalEnvironment, tex, err = c.prepareEnvironment(pool, shape, &prepared, environment)
			} else {
				physicalEnvironment, tex, err = prepareCurrentOrdinaryEnvironment(pool, actual, shape, &prepared, environment)
			}
			if err != nil {
				return tex, err
			}
			prepared.currentEnvironment = physicalEnvironment
		}
	} else if positiveSpecular && environment == nil && prepared.currentDecals == nil {
		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		tex, err = prepareCurrentOrdinarySpecularBase(pool, shape)
		if err != nil {
			return tex, err
		}
	} else if prepared.currentDecals != nil && c.displayProfile == sourceDisplayMIXTypedADD {

		baseTarget, err = access.contourBaseTarget(c.parent, c.displayProfile)
		if err != nil {
			return tex, err
		}
		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		physicalDecals, tex, err = c.window.prepareCurrentSourceDisplayDecals(pool, shape, &prepared, skin,
			c.space.extent.X, c.space.extent.Y, baseTarget)
		if err != nil {
			return tex, err
		}
		if environment != nil {
			physicalEnvironment, tex, err = c.prepareEnvironment(pool, shape, &prepared, environment)
			if err != nil {
				return tex, err
			}
			prepared.currentEnvironment = physicalEnvironment
		}
		code, err = currentEnvironmentPrimaryOutput(code, shape.Alpha, prepared.currentDecals)
		if err == nil && prepared.currentDecals.secondary {
			code, err = currentDecalSecondaryOutput(code, specularCascade)
		}
		if err != nil {
			return tex, err
		}
	} else if environment != nil && c.displayProfile.admitsEnvironmentADD() {

		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		physicalEnvironment, tex, err = c.prepareEnvironment(pool, shape, &prepared, environment)
		if err != nil {
			return tex, err
		}
		prepared.currentEnvironment = physicalEnvironment
		if sourceDisplayOrdinaryOneOneCandidate(shape) {
			var emission sourceDisplayOrdinaryOneOneEmission
			emission, slot, err = emitSourceDisplayOrdinaryOneOneForTarget(physicalEnvironment.sourceDisplayTarget, shape, &prepared, c.space.extent.X, c.space.extent.Y, false)
			code, oneOne = emission.code, &emission
		} else {
			code, err = currentEnvironmentPrimaryOutput(code, shape.Alpha, nil)
		}
		if err != nil {
			return tex, err
		}
	} else if environment != nil || prepared.currentDecals != nil {

		actual, err := access.rendererIdentity()
		if err != nil {
			return tex, err
		}
		if err = currentOrdinaryEnvironmentBackend(actual); err != nil {
			return tex, err
		}
		pool, err = access.sharedGeometry()
		if err != nil {
			return tex, err
		}
		if prepared.currentDecals != nil {
			physicalDecals, tex, err = prepareCurrentOrdinaryDecals(pool, actual, shape, &prepared, c.space.extent.X, c.space.extent.Y)
			if err != nil {
				return tex, err
			}
		}
		if environment != nil {
			physicalEnvironment, tex, err = prepareCurrentOrdinaryEnvironment(pool, actual, shape, &prepared, environment)
			if err != nil {
				return tex, err
			}
			prepared.currentEnvironment = physicalEnvironment
		}

		if !positiveSpecular {
			code, err = currentEnvironmentPrimaryOutput(code, shape.Alpha, prepared.currentDecals)
			if err != nil {
				return tex, err
			}
		}
	} else {

		if physicalBase {
			pool, err = access.sharedGeometry()
			if err != nil {
				return tex, err
			}
			if immutableCandidate && slot >= 0 && c.attempt != nil && c.attempt.captureOrdinaryTextures {
				ordinaryTextureBinding = new(UnitOrdinaryTextureBinding)
			}
			tex, err = currentImmutableOrdinaryBaseTextureBinding(pool, shape, slot, ordinaryTextureBinding)
			if err != nil {
				return tex, err
			}
			if ordinaryTextureBinding != nil {

				item := inputs.(currentImmutableOrdinaryBaseOperands).Occurrence()
				ordinaryTextureBinding.NIFSource, ordinaryTextureBinding.View = item.Source, item.View
				ordinaryTextureBinding.GeometryObject = item.Object
			}
		} else if slot >= 0 {
			if shape.Texturing == nil || slot >= len(shape.Texturing.Textures) || slot >= len(shape.TextureFiles) {
				return tex, errors.New("ordinary selected BASE has no authored descriptor")
			}
			if shape.Texturing.Textures[slot].HasTransform {
				return tex, &nap.UnsupportedCurrent{Operation: "ordinary selected BASE transform needs canonical getter before this immutable publication"}
			}
			tex, err = c.window.loadModelTexture(source, shape.TextureFiles[slot])
			if err != nil {
				return tex, err
			}
		}
		if physicalBase && oneOne != nil {

			emission, finalErr := oneOne.finalizeSource(shape, &prepared, tex, c.sourceClip)
			if finalErr != nil {
				return tex, finalErr
			}
			code, oneOne = emission.code, &emission
		} else {
			code, err = currentRawBaseOutput(shape, code)
			if err != nil {
				return tex, err
			}
		}
		if physicalBase && oneOne == nil && slot >= 0 {

			code, err = prepared.spatialBaseMipShader(code, tex, &shape.Texturing.Textures[slot])
			if err != nil {
				return tex, err
			}
			if err = c.window.checkSpatialMaterialBudget(code); err != nil {
				return tex, err
			}
		}
	}
	if foldBaseENV {
		glowEnvironment, err = prepareCurrentOrdinaryGlowEnvironment(pool, environment)
		if err != nil {
			return tex, err
		}
		if glowEnvironment != nil {
			caps, e := c.window.ObserveSourceDeviceCapabilities()
			if e != nil {
				return tex, e
			}
			if err = currentOrdinaryGlowState(caps, c.window.OrdinaryLightingState(), false); err != nil {
				return tex, err
			}
			for sampler := uint32(0); sampler < 2; sampler++ {
				if err = c.window.requireCurrentSamplerSRGB(sampler, 0); err != nil {
					return tex, err
				}
			}
			code, err = currentFoldedEnvironmentCode(code, glowEnvironment, false)
			if err != nil {
				return tex, err
			}
		}
	}
	if skinGlow {
		if err := physicalEnvironment.prepareGlow(pool, shape); err != nil {
			return tex, err
		}
	}
	if pointOwner != nil {

		if oneOne != nil && code != oneOne.code {
			return tex, unboundCurrentUnitRigid("private ONE/ONE lost its primary code")
		}
		code, err = c.window.privatePointProgram(code, unitLight, unitExtra)
		if err != nil {
			return tex, err
		}
		if oneOne != nil {
			oneOne.code = code
		}
		if env := physicalEnvironment; env != nil && env.code != "" {
			display := env.sourceDisplay.code != ""
			if display && env.sourceDisplay.code != env.code {
				return tex, unboundCurrentEnvironment("private ENV lost its display code")
			}
			env.code, err = c.window.privatePointProgram(env.code, unitLight, unitExtra)
			if err != nil {
				return tex, err
			}
			if display {
				env.sourceDisplay.code = env.code
				if g := env.glow; g != nil && g.tail.code != "" {
					g.tail.code, err = c.window.privatePointProgram(g.tail.code, unitLight, unitExtra)
					if err != nil {
						return tex, err
					}
				}
			}
		}
		if physicalDecals != nil {
			for i := range physicalDecals.passes {
				pass := &physicalDecals.passes[i]
				if pass.source == nil {
					continue
				}
				pass.code, err = c.window.privatePointProgram(pass.code, unitLight, unitExtra)
				if err != nil {
					return tex, err
				}
			}
		}
	}
	if plotLightBank && oneOne != nil && pointOwner == nil {
		oneOne.code = compiler.lightBank(oneOne.code, len(unitExtra))
		code = oneOne.code
	}
	if (unit || retainedBase) && oneOne != nil {
		if unit {
			oneOne.code = compiler.lightBank(oneOne.code, len(unitExtra))
		}
		emission, err := oneOne.finalizeSource(shape, &prepared, tex, c.sourceClip)
		if err != nil {
			return tex, err
		}
		code, oneOne = emission.code, &emission
	}
	if c.sourceClip != nil {
		if clipSkinENV {
			if err = c.sourceClip.clipSkinEnvironment(physicalEnvironment, c.target); err != nil {
				return tex, err
			}
		} else if physicalEnvironment != nil {
			return tex, &nap.UnsupportedCurrent{Operation: "primitive clip cannot omit a physical secondary pass"}
		}
		if physicalDecals != nil {
			if err = c.sourceClip.clipUnitDecals(physicalDecals, c.target); err != nil {
				return tex, err
			}
		}
		if oneOne != nil {
			if oneOne.clip == nil || *oneOne.clip != *c.sourceClip || oneOne.code != code {
				return tex, errors.New("ordinary ONE/ONE lost its finalized SOURCE clip")
			}
		} else {
			code, err = c.window.shaderText.clipProgram(*c.sourceClip, code)
			if err != nil {
				return tex, err
			}
		}
		if err = c.window.checkSpatialMaterialBudget(code); err != nil {
			return tex, err
		}
	}
	if len(unitExtra) > 0 && oneOne == nil && pointOwner == nil {
		code = compiler.lightBank(code, len(unitExtra))
		if physicalDecals != nil {
			for i := range physicalDecals.passes {
				p := &physicalDecals.passes[i]
				p.code = compiler.lightBank(p.code, len(unitExtra))
			}
		}
		if physicalEnvironment != nil {
			physicalEnvironment.code = compiler.lightBank(physicalEnvironment.code, len(unitExtra))
			physicalEnvironment.sourceDisplay.code = compiler.lightBank(physicalEnvironment.sourceDisplay.code, len(unitExtra))
			if g := physicalEnvironment.glow; g != nil && g.tail.code != "" {
				g.tail.code = compiler.lightBank(g.tail.code, len(unitExtra))
			}
		}
	}
	world, err := inputs.DrawTransform()
	if err != nil {
		return tex, err
	}
	var resident nap.GeometryResident
	var contourResident *residentGeometry
	if skin == nil {
		if generated != nil {
			if unit || flag || retainedBase {
				return tex, &nap.UnsupportedCurrent{Operation: "static generated Geometry requires its ordinary typed receiver"}
			}
			if err = c.window.prepareCurrentGeneratedGeometry(generated, part); err != nil {
				return tex, err
			}
		} else if contour, ok := inputs.(currentContourRigidOperands); ok {
			if unit || flag || retainedBase {
				return tex, &nap.UnsupportedCurrent{Operation: "contour Type1 requires its frozen ordinary receiver"}
			}
			contourResident, err = contour.prepareContourType1Resident()
			if err != nil {
				return tex, err
			}
			resident = contourResident
		} else {
			resident, _ = rigidMeshBinding(shape.CurrentGeometryData())
		}
	}

	plotBase := retainedBase && (c.legacyMap != nil || c.waterPlot)
	target := c.target
	typedBase := spatialWeightedOutput(shape) && (!unit || slot == 0)
	if baseTarget.domain {
		target = baseTarget
	} else if target.owner == nil && !flag && c.displayProfile == sourceDisplayMIXTypedADD && typedBase && (slot < 0 || slot == 0 && !hasSpatialGlow(shape)) {
		target, err = access.contourBaseTarget(c.parent, c.displayProfile)
		if err != nil {
			return tex, err
		}
	}
	if target.domain && target.profile == sourceDisplayMIXTypedADD && slot == 0 && spatialWeightedOutput(shape) && strings.Contains(code, "albedo_tex:source_color,") {

		code, err = currentRetainedBaseOutput(code, shape.Alpha, true)
		if err != nil {
			return tex, err
		}
	}
	if target.owner != nil && part.mesh != nil && part.displayTarget != target {
		return tex, errors.New("retained CURRENT geometry changed its actual target borrow")
	}
	rebuild := part.currentColorCode != code || part.bodyClass != int(class) || part.renderLayer != renderLayer || part.deferAlpha != c.deferAlpha ||
		(part.resident != nil) != (resident != nil)
	if physicalBase || retainedReplace {
		rebuild = rebuild || !currentImmutableOrdinaryBaseSameNativeInputs(part, &prepared)
	} else {
		rebuild = rebuild || part.currentSampler != prepared.currentSampler
	}
	if (unit || physicalDecals != nil || retainedBase && skin != nil) && physicalEnvironment == nil && part.currentEnvironment != nil {

		rebuild = true
	}
	if !unit && !flag && !retainedBase && !positiveSpecular && !ordinaryGlow && !contourBase && !physicalBase && physicalEnvironment == nil && physicalDecals == nil {
		rebuild = rebuild || part.currentBaseTexture != tex.ref
	} else if physicalEnvironment != nil && part.mesh != nil {
		pass := part.currentEnvironment
		rebuild = rebuild || pass == nil || pass.effect == nil ||
			pass.sourceDisplayTarget != physicalEnvironment.sourceDisplayTarget || !pass.sameGlowProgram(physicalEnvironment) ||
			(physicalEnvironment.code != "" && pass.code != "" && physicalEnvironment.code != pass.code)
		if !rebuild {
			if err := currentOrdinaryEnvironmentUV(part, &prepared); err != nil {
				return tex, err
			}
		}
	}
	if layers != nil && part.mesh != nil && !rebuild {
		rebuild = !currentBaseLayerSameUV(shape, part, &prepared)
	}
	if physicalDecals != nil && part.mesh != nil && !rebuild {
		if err := currentOrdinaryDecalRetained(part, physicalDecals); err != nil {
			return tex, err
		}
	}
	if part.mesh != nil && rebuild || (retainedBase || generated != nil) && part.mesh == nil && part.node != nil {
		if skin != nil {
			c.window.releaseCurrentSkinBinding(part)
		} else if generated != nil {
			c.window.releaseCurrentGeneratedBinding(part)
		} else {
			c.window.releaseCurrentPart(part)
		}
	}
	if part.mesh == nil {
		if deferStreams {

			packCurrentPrimaryStreams(shape, &prepared, skin)
			if layers != nil {
				if err := packCurrentBaseLayerUV(shape, &prepared); err != nil {
					return tex, err
				}
			}
		}
		prepared.renderLayer, prepared.bodyClass, prepared.deferAlpha = renderLayer, int(class), c.deferAlpha
		if generated != nil {
			carryCurrentGeneratedStorage(&prepared, part)
		} else {
			prepared.points = make([][3]float32, len(shape.Positions))
			if skin != nil {
				prepared.currentSkin, prepared.points = skin, skin.points
			}
			for index, p := range shape.Positions {
				prepared.points[index] = [3]float32{p.X, p.Z, -p.Y}
				for _, value := range prepared.points[index] {
					if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
						return tex, errors.New("ordinary rigid SOURCE has a nonfinite vertex")
					}
				}
			}
		}
		if resident != nil {
			prepared.resident = &residentSpatial{transform: world}
			if contourResident != nil {
				prepared.resident.resource = contourResident
				prepared.resident.contourType1 = true
			}
		}

		part.rigidPose.releaseRow()
		*part = prepared
		c.invalidateUntrackedCurrentLight(lightTracked)
		if oneOne != nil {
			err = c.window.createSourceDisplayOrdinaryOneOnePartUnder(root, shape, part, tex, slot, *oneOne)
		} else {
			rasterCode := code
			if unit && skin == nil && generated == nil && c.legacyMap != nil && c.sourceClip == nil &&
				c.target.owner == nil && target == baseTarget && target.owner == c.window && target.domain &&
				c.legacyMap.units != nil && c.unitParent == c.legacyMap.units.figureRoot {
				rasterCode, err = c.window.prepareRigidPose(part, code)
				if err != nil {
					return tex, err
				}
			}
			err = c.window.createSpatialPartUnderTarget(root, target, shape, part, tex, rasterCode, slot)
			if err == nil {
				err = c.window.bindRigidPage(part, part.material, rasterCode)
			}
		}
		if err != nil {
			return tex, err
		}
		part.currentColorCode, part.currentBaseTexture = code, tex.ref
	} else {
		if generated != nil && (part.currentGenerated == nil || !part.currentGenerated.sameNative(part.mesh)) {
			return tex, errors.New("ordinary cached generated draw lost its actual native allocation")
		}
		if skin != nil && !skin.sameNative(part.mesh) {
			return tex, errors.New("ordinary cached Skin draw lost its physical native allocation")
		}
		if part.resident != nil {
			if resident != part.resident.resource || !part.resident.resource.GeometryReady() || !part.resident.resource.sameNativeData(part) {
				return tex, errors.New("ordinary cached draw lost its physical resident SOURCE allocation")
			}
		}
		if unit || positiveSpecular || flag || retainedBase || ordinaryGlow || contourBase || physicalBase {
			lightless := unitLightless.complete || retainedReplace || glowEmission
			if !flag && !physicalBase && (lightless && part.currentLight != nil ||
				!lightless && (part.currentLight == nil || part.currentLight.specularProgram != (positiveSpecular || unitSpecular || unitSkinSpecular || skinSpecular || glowSecondary))) {
				return tex, &nap.UnsupportedCurrent{Operation: "retained rigid material lost its emitted primary/secondary profile"}
			}

			if slot >= 0 {
				c.invalidateUntrackedCurrentLight(lightTracked)
				if plotBase && len(tex.levels) == 0 {
					err = c.window.bindMainSampler(part, "albedo_tex", tex)
				} else if ordinaryGlow || contourBase || physicalBase || retainedReplace {

					err = bindSpatialMaterialTexture(part, part.material, "albedo_tex", "albedo", tex)
				} else if unit || flag {
					err = c.window.bindMainSampler(part, "albedo_tex", tex)
				} else {
					err = bindSpatialTexture(part, "albedo_tex", tex)
				}
				if err != nil {
					return tex, err
				}
			}
			part.currentBaseTexture = tex.ref
		}
	}
	if layers != nil {
		if err = layers.publish(c.window, part); err != nil {
			return tex, err
		}
	}
	if ordinaryGlow {

		if err = bindSpatialTexture(part, "glow_tex", glowTexture); err != nil {
			return tex, err
		}
	}
	if glowEnvironment != nil {
		if err = c.window.publishCurrentOrdinaryGlowEnvironment(part, glowEnvironment); err != nil {
			return tex, err
		}
	}
	if physicalDecals != nil {
		keepEnvironment := physicalEnvironment != nil && physicalEnvironment.source.Sampler.Enabled &&
			physicalEnvironment.physical[2] != nil && part.currentEnvironment != nil &&
			part.currentEnvironment.material != nil
		if err = c.publishDecals(shape, part, physicalDecals, keepEnvironment); err != nil {
			return tex, err
		}
	}
	if physicalEnvironment != nil {
		if err = c.window.publishCurrentOrdinaryEnvironment(shape, part, physicalEnvironment); err != nil {
			return tex, err
		}
	}

	part.selectRigidUniforms(silvestris.X2() && (unit || flag || plotBase))
	if part.currentLight != nil {
		light := unitLight
		if retainedBase || ordinaryGlow || contourBase {
			light = retainedLight
		} else if !unit && !plotLightBank {
			light, err = currentOrdinarySunOperands(inputs, canonicalSun)
			if err != nil {
				return tex, err
			}
		}
		unitLight = light
	}
	writes := rigidPublication{
		access: access, pool: pool, projected: projected, slot: slot,
		light: unitLight, extra: unitExtra, pointOwner: pointOwner, tracked: lightTracked,
		emission: flag || unitLightless.complete || treeEmission || packetEmission.valid() || ordinaryLight0Color.valid,
		sourceUV: retainedBase || ordinaryGlow || physicalBase || contourBase,
		primary:  packetEmission.primary,
	}
	err = c.publishRigid(inputs, shape, part, world, &writes)
	if err == nil && c.packetSun != nil && !lightTracked && !unit && !flag && skin == nil && !privateRig && environment == nil && len(unitExtra) == 0 {
		if packetEmission.primary != nil {
			c.packetSun.active = packetEmission.retained
		} else if (ordinaryGlow || physicalBase) && part.currentLight != nil && shape.Raster.Vertex != nil && shape.Raster.Vertex.Light == 1 && unitLight.Kind == nap.DynamicDirectionalLight {
			c.packetSun.active = unitLight
		}
	}
	c.recordOrdinaryTextureBinding(ordinaryTextureBinding, part, err)
	if err == nil && unit && !unitSpecular && skin == nil && oneOne == nil && environment == nil && physicalDecals == nil && len(projected) == 0 && slot == 0 && tree == nil && len(tex.levels) == 0 {
		c.rememberUnitBase(inputs, shape, part, len(unitExtra))
	}
	return tex, err
}

type rigidPublication struct {
	access                      drawAccess
	pool                        *GeometryResidency
	projected                   []*nap.CurrentEffectObservation
	slot                        int
	light                       nap.CurrentBoundLight
	extra                       []nap.CurrentBoundLight
	pointOwner                  *nap.CurrentTree
	tracked, emission, sourceUV bool
	primary                     *vec3
}

func (c currentDrawContext) publishRigid(inputs currentRigidDrawOperands, shape *nap.RestShape, part *spatialPart, world [12]float64, values *rigidPublication) error {
	var err error
	slot, pool, projected := values.slot, values.pool, values.projected
	if part.currentLight != nil {
		modelWorld, err := inputs.DrawWorld()
		if err != nil {
			return err
		}
		c.invalidateUntrackedCurrentLight(values.tracked)
		published, err := c.window.publishCurrentRigidLightBank(shape, part, modelWorld, values.light, values.extra, values.pointOwner)
		if err != nil {
			return err
		}
		if !published {
			return &nap.UnsupportedCurrent{Operation: "ordinary rigid primary publication was refused: " + part.currentLight.issue}
		}
	}
	c.invalidateUntrackedCurrentLight(values.tracked)
	if err = c.publishTransform(part, world); err != nil {
		return err
	}
	s := scene{w: c.window}
	if c.sourceClip != nil {
		c.sourceClip.publish(&s, part)
	}
	if values.emission && part.currentLight == nil && shape.Texturing.ApplyMode != 0 {
		v := shape.Material.Emissive
		value := vec3{v.X, v.Y, v.Z}
		if values.primary != nil {
			value = *values.primary
		}
		part.publishRigidEmission(&s, value)
	}
	if slot >= 0 {
		if values.sourceUV {
			if part.mapping == nil {
				part.mapping = &spatialUV{slot: slot}
			}
			err = updateCurrentSpatialReaderUV(&s, part.material, part.mapping, shape.Texturing.Textures[slot], "source")
		} else {
			err = updateSpatialUV(&s, part, shape, slot)
		}
		if err != nil {
			return err
		}
	}
	if shape.Material != nil {
		part.publishRigidOpacity(&s, shape.Material.Alpha)
	}
	if part.glowMapping != nil {
		if !hasSpatialGlow(shape) || !shape.Texturing.Textures[4].HasTransform {
			return unboundCurrentOrdinaryGlow("retained GLOW lost its live Map4")
		}
		if err = updateCurrentSpatialReaderUV(&s, part.material, part.glowMapping, shape.Texturing.Textures[4], "glow"); err != nil {
			return err
		}
	}
	if s.err != nil {
		return s.err
	}
	if pool == nil {
		pool, err = values.access.sharedGeometry()
		if err != nil {
			return err
		}
	}

	frame := c.space.textureFrame()
	if len(projected) == 1 {
		err = pool.bindCurrentType1Texture(part, projected[0], frame)
	} else if c.plotFog != nil {

		err = c.window.bindCurrentMapTextureMaterial(part, &c.plotFog.currentMapTextureMaterial, frame)
	} else {

		err = c.window.bindCurrentMapTextureMaterial(part, &currentMapTextureMaterial{pool: pool, frame: frame}, frame)
	}
	if err != nil {
		return err
	}
	if !part.visible {
		s.set(part.node, "set_visible", true)
		part.visible = s.err == nil
	}
	return s.err
}

func (c currentDrawContext) prepareRetainedBase(shape *nap.RestShape, part *spatialPart, slot int, prepare func() error, worldContourSkin bool) error {
	if prepare != nil {
		return prepare()
	}
	if c.space.kind != currentDrawSourceWorld && !(c.space.kind == currentDrawMap && worldContourSkin) {
		return errors.New("ordinary retained BASE lacks its owning draw preparation")
	}
	if slot < 0 {
		return nil
	}
	if slot != 0 {
		return errors.New("SOURCE BASE preparation requires Map0")
	}
	if c.waterPlot || worldContourSkin {

		if shape.Texturing == nil || len(shape.Texturing.Textures) == 0 || !shape.Texturing.Textures[slot].Enabled {
			return errors.New("Plot BASE lost its observed Map0")
		}
		_, _, err := currentSpatialTextureUV(shape.Texturing.Textures[slot])
		return err
	}
	sampler, err := c.prepareSourceBase(shape)
	if err != nil {
		return err
	}
	part.currentSampler = sampler
	return nil
}
