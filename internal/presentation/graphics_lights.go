// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

func SelectGraphicsLight(asset *nap.CurrentAsset, name string) (int, error) {
	if asset == nil || asset.Origin == nil {
		return -1, errors.New("graphics light has no SOURCE owner")
	}
	origin := asset.Origin
	tree := origin.Tree()
	directional, err := tree.FindCurrentLight(origin.Root(), nap.DynamicDirectionalLight)
	if err != nil {
		return -1, err
	}
	ambient, err := tree.FindCurrentLight(origin.Root(), nap.DynamicAmbientLight)
	if err != nil {
		return -1, err
	}
	if directional < 0 || ambient < 0 {
		return -1, errors.New("graphics SOURCE lacks a reachable Directional/Ambient pair")
	}

	if err := tree.ClearParent(directional); err != nil {
		return -1, err
	}
	if err := tree.CopyCurrentLightAmbient(directional, ambient); err != nil {
		return -1, err
	}
	local, err := tree.Local(directional)
	if err != nil {
		return -1, err
	}
	world, err := tree.World(directional)
	if err != nil {
		return -1, err
	}
	local.Translation, local.Rotation = world.Translation, world.Rotation
	if err := tree.SetLocal(directional, local); err != nil {
		return -1, err
	}
	if err := tree.Update(directional, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true}); err != nil {
		return -1, err
	}
	if err := tree.SetName(directional, name); err != nil {
		return -1, err
	}
	return directional, nil
}

func entityLightPose() (lsystem.DefinitionTransform, error) {
	sa, ca := particlemath.SinCos(math.Float32frombits(0xc00074cc))
	sb, cb := particlemath.SinCos(math.Float32frombits(0x3edf66f3))
	a := lsystem.DefinitionTransform{Rotation: [9]float32{ca, sa, 0, -sa, ca, 0, 0, 0, 1}, Scale: 1}
	b := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, cb, sb, 0, -sb, cb}, Scale: 1}
	return lsystem.ComposeInstanceTransform(b, a, lsystem.DefinitionPrecision24)
}

type EntityLighting struct {
	Tree        *nap.CurrentTree
	Root, Light int
}

func (g EntityLighting) NewWidgetEnvironment(tree *nap.CurrentTree, out *nap.CurrentAVSlot) (int, error) {
	root := tree.NewNode("")
	ref, err := tree.AVReference(root)
	if err != nil {
		return -1, err
	}
	if err = out.Set(ref); err != nil {
		return -1, err
	}
	if g.Tree == nil {
		return -1, errors.New("private scene lacks its existing EntWidgetLight")
	}
	light, err := g.Tree.EffectReference(g.Light)
	if err != nil {
		return -1, err
	}
	if err = tree.AttachEffectReference(root, light); err != nil {
		return -1, err
	}
	return root, tree.RefreshLightScopes(root)
}

func (g *EntityLighting) Initialize(issuer *nap.EffectIssuer, clock *nap.InlineTimeCache) error {
	if g.Tree != nil {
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
	g.Tree = tree
	g.Root = tree.NewNode("")
	local, err := tree.Local(g.Root)
	if err != nil {
		return err
	}

	local.Rotation = pose.Rotation
	if err := tree.SetLocal(g.Root, local); err != nil {
		return err
	}
	g.Light, err = tree.NewDynamicEffect(issuer, nap.DynamicDirectionalLight, "EntWidgetLight")
	if err != nil {
		return err
	}
	one := nap.NIFVec3{X: 1, Y: 1, Z: 1}
	ambient := math.Float32frombits(0x3e99999a)
	if err := tree.SetCurrentLightDiffuse(g.Light, one); err != nil {
		return err
	}
	if err := tree.SetCurrentLightSpecular(g.Light, one); err != nil {
		return err
	}
	if err := tree.SetCurrentLightAmbient(g.Light, nap.NIFVec3{X: ambient, Y: ambient, Z: ambient}); err != nil {
		return err
	}
	if err := tree.Attach(g.Root, g.Light, false); err != nil {
		return err
	}
	return tree.Update(g.Root, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true})
}
