// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type GeneratedModelNamespace uint8

const (
	GeneratedModelMapSign GeneratedModelNamespace = 1
	GeneratedModelCity    GeneratedModelNamespace = 2
)

type GeneratedModelRootIdentity struct {
	Namespace          GeneratedModelNamespace
	Session            uintptr
	Generation, Serial uint64
	Root               int
}

func (id GeneratedModelRootIdentity) IsZero() bool {
	return id == (GeneratedModelRootIdentity{})
}

func (id GeneratedModelRootIdentity) Validate() error {
	if (id.Namespace != GeneratedModelMapSign && id.Namespace != GeneratedModelCity) || id.Session == 0 || id.Generation == 0 || id.Serial == 0 || id.Root < 0 {
		return errors.New("generated model root lacks its existing owner namespace/identity")
	}
	return nil
}

type OrdinaryEffectDraw struct {
	Identity      nap.CurrentImportIdentity  `json:"-"`
	GeneratedRoot GeneratedModelRootIdentity `json:"-"`
	RenderClass   int32
	SourceKey     int32
	DrawFlag      bool

	CanonicalSun nap.CurrentEffectProvenance `json:"-"`
	ModelWorld   lsystem.DefinitionTransform
	View         UnitCurrentView
	Packet       *OrdinaryRenderPacket `json:"-"`
}

type OrdinaryEffectLifetimes struct {
	Complete       bool
	Roots          []nap.CurrentImportIdentity  `json:"-"`
	Symbols        *OrdinaryRootSet             `json:"-"`
	GeneratedRoots []GeneratedModelRootIdentity `json:"-"`
}

func CaptureOrdinaryEffectDraw(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, process *ParticleProcess) (*OrdinaryEffectDraw, error) {
	if origin == nil || origin.Tree() == nil || origin.Identity().IsNull() || root < 0 || root != origin.Root() {
		return nil, errors.New("ordinary DRAW lacks its physical CURRENT import/root")
	}
	tree := origin.Tree()
	if err := tree.PrepareDraw(root); err != nil {
		return nil, err
	}
	return CapturePreparedOrdinaryEffectDraw(origin, root, source, class, key, flag, process)
}

func CapturePreparedOrdinaryEffectDraw(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, process *ParticleProcess) (*OrdinaryEffectDraw, error) {
	return captureOrdinaryEffectSnapshot(origin, root, source, class, key, flag, process, nap.CurrentCullProjection{})
}

func captureOrdinaryEffectSnapshot(origin *nap.CurrentImport, root int, source string, class, key int32, flag bool, process *ParticleProcess, projection nap.CurrentCullProjection) (*OrdinaryEffectDraw, error) {
	if err := ordinaryRenderPacketOrigin(origin, root); err != nil {
		return nil, err
	}
	tree := origin.Tree()
	view, err := origin.View(root, -1)
	if err != nil {
		return nil, err
	}
	var snapshot *nap.CurrentTree
	if projection.IsZero() {
		snapshot, err = CloneCurrentDraw(tree, root, process)
	} else {
		snapshot, err = tree.SnapshotCullDraw(projection, func() (*nap.CurrentTree, error) {
			return CloneCurrentTree(tree, new(nap.InlineTimeCache), process)
		})
	}
	if err != nil {
		return nil, err
	}
	world, err := snapshot.World(root)
	if err != nil {
		return nil, err
	}
	return &OrdinaryEffectDraw{ModelWorld: world, Identity: origin.Identity(), RenderClass: class, SourceKey: key, DrawFlag: flag,
		View: UnitCurrentView{Tree: snapshot, View: view, Source: source, Cull: projection}}, nil
}

func (d *OrdinaryEffectDraw) Validate() error {
	if d == nil {
		return errors.New("ordinary DRAW has no immutable physical CURRENT view")
	}
	imported, generated := !d.Identity.IsNull(), !d.GeneratedRoot.IsZero()
	if !imported && !generated {
		return errors.New("ordinary DRAW has no immutable physical CURRENT view")
	}
	if imported && generated {
		return errors.New("ordinary DRAW requires exactly one physical root identity")
	}
	if generated {
		if err := d.GeneratedRoot.Validate(); err != nil {
			return err
		}
		if d.Packet == nil {
			return errors.New("generated model DRAW requires its immutable packet")
		}
	}
	if (d.View.Tree != nil) == (d.Packet != nil) {
		return errors.New("ordinary DRAW requires exactly one immutable representation")
	}
	if d.Packet != nil {
		p := d.Packet
		if generated {
			if !p.identity.IsNull() || p.generatedRoot != d.GeneratedRoot || p.rootView.Space != -1 ||
				p.rootView.Root != d.GeneratedRoot.Root || p.rootView.Import != -1 || p.source != "" {
				return errors.New("generated packet DRAW changed its physical root namespace")
			}
			return nil
		}
		if !p.generatedRoot.IsZero() {
			return errors.New("imported packet DRAW also contains a generated root")
		}
		if p.identity != d.Identity || p.rootView.Space != -1 || p.rootView.Root < 0 || p.rootView.Import < 0 {
			return errors.New("ordinary packet DRAW changed its physical root namespace")
		}

		return nil
	}
	if d.View.View.Space != -1 || d.View.View.Root < 0 {
		return errors.New("ordinary DRAW has no immutable physical CURRENT view")
	}
	origin, exists := d.View.Tree.ImportAt(d.View.View.Import)
	if !exists || origin == nil || origin.Identity() != d.Identity || origin.Root() != d.View.View.Root {
		return errors.New("ordinary DRAW changed its physical import namespace")
	}
	return nil
}

func (d *OrdinaryEffectDraw) RootView() nap.CurrentView {
	if d.Packet != nil {
		return d.Packet.RootView()
	}
	return d.View.View
}
func (d *OrdinaryEffectDraw) Source() string {
	if d.Packet != nil {
		return d.Packet.Source()
	}
	return d.View.Source
}
