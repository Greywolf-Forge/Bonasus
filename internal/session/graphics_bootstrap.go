//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"
	"math"
	"os"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/presentationdiag"
)

type graphicsLight struct {
	asset  *nap.CurrentAsset
	object int
}

type graphicsLighting struct {
	failure                         error
	sunCapture                      *nap.CurrentLightCapture
	units, sun, terrain, mechanical graphicsLight
	entityTree                      *nap.CurrentTree
	entityRoot, entityLight         int
}

func (lights *graphicsLighting) captureNamed() (unit, mech *nap.CurrentLightCapture, err error) {
	if lights == nil || lights.failure != nil {
		return nil, nil, nil
	}
	capture := func(l graphicsLight) (*nap.CurrentLightCapture, error) {
		if l.asset == nil || l.asset.Origin == nil {
			return nil, nil
		}
		return l.asset.Origin.Tree().CaptureCurrentLight(l.object)
	}
	if unit, err = capture(lights.units); err != nil {
		return nil, nil, err
	}
	mech, err = capture(lights.mechanical)
	return unit, mech, err
}

func (h *services) initGraphicsAssets(p gamecore.Provider) (err error) {
	bound, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	if bound != h {
		return errors.New("graphics asset bootstrap has a foreign session owner")
	}
	if h.graphicsAssetsAttempted || h.graphicsAssets != nil || h.graphicsLights != nil {
		return errors.Join(errors.New("graphics asset bootstrap already attempted"), h.graphicsAssetsFailure)
	}
	h.graphicsAssetsAttempted = true
	defer func() { h.graphicsAssetsFailure = err }()

	process := nap.ProcessEffects()

	if err := process.InitializeGameSourceTextureErrors(func(message string) { fmt.Fprintln(os.Stderr, message) }); err != nil {
		return fmt.Errorf("initialize graphics texture errors: %w", err)
	}

	if h.sourceFileSystem != nil {
		if err := process.BindSourceFileSystem(h.sourceFileSystem); err != nil {
			return fmt.Errorf("bind graphics source presence: %w", err)
		}
	}
	if err := process.InitializeGameSourceFiles(); err != nil {
		return fmt.Errorf("initialize graphics source files: %w", err)
	}
	if err := process.InitializeGameClonePolicy(); err != nil {
		return fmt.Errorf("initialize graphics clone policy: %w", err)
	}

	if err := process.EnableHostEmitterCacheNullInitialization(); err != nil {
		return fmt.Errorf("initialize host emitter cache: %w", err)
	}
	process.SetRefusedControllerReport(refusedControllerReport(h.presentationDiagnostics))
	if err := h.particleProcess.BindCurrentGeometryDataProcess(process); err != nil {
		return fmt.Errorf("bind graphics GeometryData process: %w", err)
	}
	owner, err := nap.NewCurrentAssetsWithPathBankProcess(h.catalog, process, &h.inlineTime,
		presentation.CurrentAssetRuntimeResolver(h.particleProcess), h.particleProcess.Random(), h.particleProcess)
	if err != nil {
		return err
	}
	h.graphicsAssets = owner
	owner.SetRefusedModelReport(func(file string, cause error) {
		fmt.Fprintf(os.Stderr, "Model %s failed to load: %v\n", file, cause)
	})
	if h.presentationDiagnostics != nil && h.presentationDiagnostics.Policy() == presentationdiag.Degrade {
		owner.SetPackedTextureRepair(func(model, leaf, matched string) {
			fmt.Fprintf(os.Stderr, "Resolved missing texture %q in %q from the same mod archive at %q\n", leaf, model, matched)
		})
	}
	if h.applicationCRT != nil {
		borrow, err := h.applicationCRT.graphicsBorrower()
		if err != nil {
			return fmt.Errorf("bind graphics application CRT: %w", err)
		}
		if err := gfc.BindFFontMultibyteConversionState(owner, borrow); err != nil {
			return fmt.Errorf("bind graphics font CRT borrower: %w", err)
		}
	}

	if err := gfc.BindFFontCharacterInputs(owner); err != nil {
		return fmt.Errorf("bind graphics font character inputs: %w", err)
	}
	return nil
}

func (h *services) initGraphics(p gamecore.Provider) (err error) {
	bound, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	if bound != h {
		return errors.New("graphics bootstrap has a foreign session owner")
	}
	if h.graphicsLightsAttempted || h.graphicsLights != nil {
		cause := h.graphicsLightsFailure
		if cause == nil && h.graphicsLights != nil {
			cause = h.graphicsLights.failure
		}
		return errors.Join(errors.New("graphics bootstrap already attempted"), cause)
	}
	if !h.graphicsAssetsAttempted || h.graphicsAssets == nil || h.graphicsAssetsFailure != nil {
		return errors.Join(errors.New("graphics bootstrap requires completed asset initialization"), h.graphicsAssetsFailure)
	}
	h.graphicsLightsAttempted = true
	defer func() { h.graphicsLightsFailure = err }()
	owner := h.graphicsAssets

	if err := h.pointer.motionSource.constructThrone(); err != nil {
		return err
	}
	manager := &graphicsLighting{entityRoot: -1, entityLight: -1}
	h.graphicsLights = manager

	defer func() { manager.failure = err }()

	for _, request := range []struct {
		tag, name string
		target    *graphicsLight
	}{
		{"LIGHTING_UNITS", "Civ4UnitLight", &manager.units},
		{"LIGHTING_SUNLIGHT", "Civ4SunLight", &manager.sun},
		{"LIGHTING_TERRAINLIGHT", "Civ4TerrainLight", &manager.terrain},
		{"LIGHTING_MECHLIGHT", "Civ4MechLight", &manager.mechanical},
	} {
		path, err := InterfaceGraphic(p, request.tag)
		if err != nil {
			return fmt.Errorf("%s: %w", request.tag, err)
		}

		_ = presentation.ProcessPresentationSeconds()
		asset, err := owner.Acquire(path, 2)
		if err != nil {
			return fmt.Errorf("%s: %w", request.tag, err)
		}
		*request.target, err = selectGraphicsLight(asset, request.name)
		if err != nil {
			return fmt.Errorf("%s: %w", request.tag, err)
		}
	}
	return manager.initEntityLight(nap.ProcessEffects(), &h.inlineTime)
}

func selectGraphicsLight(asset *nap.CurrentAsset, name string) (graphicsLight, error) {
	if asset == nil || asset.Origin == nil {
		return graphicsLight{}, errors.New("graphics light has no SOURCE owner")
	}
	origin := asset.Origin
	tree := origin.Tree()
	directional, err := tree.FindCurrentLight(origin.Root(), nap.DynamicDirectionalLight)
	if err != nil {
		return graphicsLight{}, err
	}
	ambient, err := tree.FindCurrentLight(origin.Root(), nap.DynamicAmbientLight)
	if err != nil {
		return graphicsLight{}, err
	}
	if directional < 0 || ambient < 0 {
		return graphicsLight{}, errors.New("graphics SOURCE lacks a reachable Directional/Ambient pair")
	}

	if err := tree.ClearParent(directional); err != nil {
		return graphicsLight{}, err
	}
	if err := tree.CopyCurrentLightAmbient(directional, ambient); err != nil {
		return graphicsLight{}, err
	}
	local, err := tree.Local(directional)
	if err != nil {
		return graphicsLight{}, err
	}
	world, err := tree.World(directional)
	if err != nil {
		return graphicsLight{}, err
	}
	local.Translation, local.Rotation = world.Translation, world.Rotation
	if err := tree.SetLocal(directional, local); err != nil {
		return graphicsLight{}, err
	}
	if err := tree.Update(directional, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true}); err != nil {
		return graphicsLight{}, err
	}
	if err := tree.SetName(directional, name); err != nil {
		return graphicsLight{}, err
	}
	return graphicsLight{asset: asset, object: directional}, nil
}

func entityLightPose() (lsystem.DefinitionTransform, error) {
	sa, ca := particlemath.SinCos(math.Float32frombits(0xc00074cc))
	sb, cb := particlemath.SinCos(math.Float32frombits(0x3edf66f3))
	a := lsystem.DefinitionTransform{Rotation: [9]float32{ca, sa, 0, -sa, ca, 0, 0, 0, 1}, Scale: 1}
	b := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, cb, sb, 0, -sb, cb}, Scale: 1}
	return lsystem.ComposeInstanceTransform(b, a, lsystem.DefinitionPrecision24)
}

func (g *graphicsLighting) initEntityLight(issuer *nap.EffectIssuer, clock *nap.InlineTimeCache) error {
	if g.entityTree != nil {
		return errors.New("EntWidgetLight already constructed")
	}
	pose, err := entityLightPose()
	if err != nil {
		return err
	}
	tree := issuer.NewCurrentTree(clock)
	if tree == nil {
		return errors.New("EntWidgetLight has no initialized process issuer")
	}
	g.entityTree = tree
	g.entityRoot = tree.NewNode("")
	local, err := tree.Local(g.entityRoot)
	if err != nil {
		return err
	}

	local.Rotation = pose.Rotation
	if err := tree.SetLocal(g.entityRoot, local); err != nil {
		return err
	}
	g.entityLight, err = tree.NewDynamicEffect(issuer, nap.DynamicDirectionalLight, "EntWidgetLight")
	if err != nil {
		return err
	}
	one := nap.NIFVec3{X: 1, Y: 1, Z: 1}
	ambient := math.Float32frombits(0x3e99999a)
	if err := tree.SetCurrentLightDiffuse(g.entityLight, one); err != nil {
		return err
	}
	if err := tree.SetCurrentLightSpecular(g.entityLight, one); err != nil {
		return err
	}
	if err := tree.SetCurrentLightAmbient(g.entityLight, nap.NIFVec3{X: ambient, Y: ambient, Z: ambient}); err != nil {
		return err
	}
	if err := tree.Attach(g.entityRoot, g.entityLight, false); err != nil {
		return err
	}
	return tree.Update(g.entityRoot, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true})
}
