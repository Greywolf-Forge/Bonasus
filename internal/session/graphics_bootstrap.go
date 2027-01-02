//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"
	"os"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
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
	owner.SetResourceManagerLog(func(failure nap.CurrentResourceFailure) error {
		_, err := os.Stderr.WriteString(failure.Message)
		return err
	})
	owner.SetRefusedModelReport(func(file string, cause error) {
		fmt.Fprintf(os.Stderr, "Model %s failed to load: %v\n", file, cause)
	})
	if h.presentationDiagnostics != nil && h.presentationDiagnostics.Policy() == presentationdiag.Degrade {
		owner.SetExtendedNAP(func(msg string) { fmt.Fprintln(os.Stderr, msg) })
		owner.SetDDSCapsRepair(func(h nap.DDSHeaderIssue) {
			fmt.Fprintf(os.Stderr, "Recovered %q with missing DDSD_CAPS (flags %#x, caps %#x, %s %dx%d, %d levels)\n", h.Path, h.Flags, h.Caps, h.FourCC, h.Width, h.Height, h.Levels)
		})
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
	object, err := presentation.SelectGraphicsLight(asset, name)
	if err != nil {
		return graphicsLight{}, err
	}
	return graphicsLight{asset: asset, object: object}, nil
}

func (g *graphicsLighting) initEntityLight(issuer *nap.EffectIssuer, clock *nap.InlineTimeCache) error {
	if g.entityTree != nil {
		return errors.New("EntWidgetLight already constructed")
	}
	entity := presentation.EntityLighting{Root: g.entityRoot, Light: g.entityLight}
	err := entity.Initialize(issuer, clock)
	g.entityTree, g.entityRoot, g.entityLight = entity.Tree, entity.Root, entity.Light
	return err
}
