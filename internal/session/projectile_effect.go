// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

const (
	ProjectileFlightPath int32 = 1
	ProjectileImpactPath int32 = 0xB
)

type projectileEffect struct {
	target, base                        [3]float32
	speed, duration, tail, arc, heading float32
	impacted, fadeTail, initialized     bool
	node                                nap.CurrentAVSlot
	savedRotation                       [9]float32
	savedTranslation                    [3]float32
}

type projectileInitialization struct {
	definition func(int) (speed, arc float32, err error)
	target     func(*ordinaryEffectInstance) error
}

func newProjectileEffect(profile nap.EffectConstructionProfile) *projectileEffect {
	origin := [3]float32{profile.AVOrigin.X, profile.AVOrigin.Y, profile.AVOrigin.Z}
	return &projectileEffect{target: origin, base: origin, heading: -20, fadeTail: true}
}

func (e *ordinaryEffectInstance) initializeProjectile(c projectileInitialization) error {
	p := e.projectile
	if p == nil || e.model == nil {
		return errors.New("projectile: model is missing")
	}
	if c.definition == nil {
		return errors.New("projectile: effect lookup is missing")
	}
	speed, arc, err := c.definition(e.id)
	if err != nil {
		return err
	}
	p.speed, p.arc = speed, arc
	epsilon := float64(projectileArcEpsilon())
	if pc24.Sub(float64(p.arc), epsilon) < 0 && pc24.Add(epsilon, float64(p.arc)) > 0 {
		p.arc = float32(epsilon)
	}
	if p.speed <= 0 {
		p.speed = 100
	}
	p.tail = .5
	if c.target == nil {
		return errors.New("projectile: source or mission target query is missing")
	}
	if err := c.target(e); err != nil {
		return err
	}
	p.impacted = false
	local, err := e.model.projectileLocal()
	if err != nil {
		return err
	}
	p.duration = projectileDuration(local.Translation, p.target, p.speed)
	if err := e.model.animation.start(ProjectileFlightPath); err != nil {
		return err
	}
	p.initialized = true
	return nil
}

func (m *ordinaryEffectModel) projectileLocal() (lsystem.DefinitionTransform, error) {
	if m == nil || m.tree == nil || m.root < 0 {
		return lsystem.DefinitionTransform{}, errors.New("projectile lost its physical model Local")
	}
	return m.tree.Local(m.root)
}

func (e *ordinaryEffectInstance) projectilePosition(point [3]float32) error {
	if e.position == nil {
		return &nap.UnsupportedCurrent{Operation: "projectile: position handler is missing"}
	}
	return e.position(e.model, point)
}

func (e *ordinaryEffectInstance) projectileAlpha(value float32) error {
	m := e.model
	if m == nil || m.tree == nil {
		return errors.New("projectile alpha lost its physical model")
	}
	return m.tree.SetCurrentEntityAlpha(m.root, &m.alphaState, &m.fields.Flags, &m.alpha, value)
}

func (e *ordinaryEffectInstance) updateProjectile(delta float32) error {
	p := e.projectile
	if p == nil || e.model == nil || !p.initialized {
		return &nap.UnsupportedCurrent{Operation: "projectile: motion started without a duration"}
	}
	elapsed := pc24.Add(float64(delta), float64(e.clock.elapsed))
	e.clock.elapsed = float32(elapsed)
	if elapsed < float64(p.duration) {
		return e.flyProjectile(delta, elapsed)
	}
	return e.followProjectile()
}

func (e *ordinaryEffectInstance) flyProjectile(delta float32, elapsed float64) error {
	p := e.projectile
	if e.process == nil {
		return errors.New("projectile flight lost its process construction words")
	}
	profile := e.process.ConstructionProfile()
	origin := [3]float32{profile.AVOrigin.X, profile.AVOrigin.Y, profile.AVOrigin.Z}
	if p.base == origin {
		local, err := e.model.projectileLocal()
		if err != nil {
			return err
		}
		p.base = local.Translation
	}
	base := p.base
	u, arcOffset := pc24.ProjectileArc(pc24.Div(elapsed, float64(p.duration)), p.arc)
	direction, distance := projectileDirection(p.target, base)
	if p.heading < -10 {
		local, err := e.model.projectileLocal()
		if err != nil {
			return err
		}
		p.heading = lsystem.RotationFirstAnglePC24(local.Rotation)
	}
	p.heading = projectileHeading(delta, p.heading, pc24.Atan2(direction[0], direction[1]))
	step := float32(pc24.Mul(float64(delta), float64(p.speed)))
	direction, _ = presentation.NormalizeEntityDirectionPC24(direction)
	if distance < step {
		step = distance
	}

	dx := pc24.Mul(float64(direction[0]), float64(step))
	dy := float32(pc24.Mul(float64(direction[1]), float64(step)))
	dz := float32(pc24.Mul(float64(direction[2]), float64(step)))
	next := [3]float32{
		float32(pc24.Add(float64(base[0]), dx)),
		float32(pc24.Add(float64(base[1]), float64(dy))),
		float32(pc24.Add(float64(dz), float64(base[2]))),
	}
	point := next
	point[2] = float32(pc24.Add(pc24.Mul(float64(arcOffset), 100), float64(next[2])))
	if err := e.projectilePosition(point); err != nil {
		return err
	}
	p.base = next
	if !p.fadeTail && u > .25 {
		difference := pc24.Sub(float64(u), .25)
		alpha := float32(pc24.Sub(1, pc24.Add(difference, difference)))
		if alpha >= 1 {
			alpha = 1
		}
		return e.projectileAlpha(alpha)
	}
	return nil
}

func projectileNodeWorld(ref nap.CurrentAVReference) (lsystem.DefinitionTransform, error) {
	tree, object, err := ref.Resolve()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return tree.World(object)
}

func (e *ordinaryEffectInstance) followProjectile() error {
	p, model := e.projectile, e.model
	if !p.impacted {
		if err := model.animation.start(ProjectileImpactPath); err != nil {
			return err
		}
		p.impacted = true
		if node := p.node.Borrow(); !node.IsNull() {
			world, err := projectileNodeWorld(node)
			if err != nil {
				return err
			}
			p.savedRotation, p.savedTranslation = world.Rotation, world.Translation
		}
	}
	if node := p.node.Borrow(); !node.IsNull() && model != nil && model.root >= 0 {
		parent, err := model.tree.Parent(model.root)
		if err != nil {
			return err
		}
		if parent < 0 {
			world, err := projectileNodeWorld(node)
			if err != nil {
				return err
			}
			local, err := model.projectileLocal()
			if err != nil {
				return err
			}

			dz := float32(pc24.Sub(float64(world.Translation[2]), float64(p.savedTranslation[2])))
			point := [3]float32{
				float32(pc24.Add(pc24.Sub(float64(world.Translation[0]), float64(p.savedTranslation[0])), float64(local.Translation[0]))),
				float32(pc24.Add(pc24.Sub(float64(world.Translation[1]), float64(p.savedTranslation[1])), float64(local.Translation[1]))),
				float32(pc24.Add(float64(dz), float64(local.Translation[2]))),
			}
			rotation := local.Rotation
			if inverse, ok := lsystem.InverseInstanceRotationPC24(world.Rotation); ok {
				first := lsystem.MultiplyInstanceRotations(local.Rotation, p.savedRotation, lsystem.DefinitionPrecision24)
				rotation = lsystem.MultiplyInstanceRotations(first, inverse, lsystem.DefinitionPrecision24)
			}
			if err := e.projectilePosition(point); err != nil {
				return err
			}

			root, err := model.tree.AVReference(model.root)
			if err != nil {
				return err
			}

			if err := root.StoreMeshUpdateLocalRotation(rotation); err != nil {
				return err
			}
			p.savedRotation, p.savedTranslation = world.Rotation, world.Translation
		}
	}
	q := float32(pc24.Div(pc24.Sub(float64(e.clock.elapsed), float64(p.duration)), float64(p.tail)))
	if p.fadeTail && q > .5 {
		difference := pc24.Sub(float64(q), .5)
		return e.projectileAlpha(float32(pc24.Sub(1, pc24.Add(difference, difference))))
	}
	return nil
}

func (e *ordinaryEffectInstance) projectileExpired() (bool, error) {
	if e.projectile == nil || !e.projectile.initialized {
		return false, &nap.UnsupportedCurrent{Operation: "projectile: duration is uninitialized"}
	}
	p := e.projectile
	return pc24.Add(float64(p.tail), float64(p.duration)) < float64(e.clock.elapsed), nil
}
