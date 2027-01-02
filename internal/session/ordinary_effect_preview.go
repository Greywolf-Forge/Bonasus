// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type EffectPreviews struct {
	Assets           *nap.CurrentAssets
	Pages            int32
	Tables           EffectAnimationTables
	current          *EffectPreview
	index            *animationAssociations
	receiverDisabled *bool
}

type EffectAnimationTables interface {
	PathEntries(int32) ([]presentation.UnitPathEntry, error)
	PathMission(int32) (bool, error)
	CategoryBase(int32) (int32, error)
	CategoryDefault(int32) (int32, error)
}

type EffectKFMObservation struct {
	SHA256, Model string
	Rebound       *bool
}

type EffectPreview struct {
	scene    *EffectPreviews
	model    *ordinaryEffectModel
	KFM      EffectKFMObservation
	Selected []uint16
	Commands []AnimationTrigger
}

type previewQueries struct {
	EffectAnimationTables
	p *EffectPreview
}

func (q previewQueries) check() error {
	p := q.p
	if p == nil || p.scene == nil || p.scene.current != p || p.model == nil || p.model.retiring || p.model.retired {
		return errors.New("retired animation preview")
	}
	a := p.model.animation
	if a == nil || a.context == nil || a.wrapper == nil || a.context.association.source != p.model || a.context.association.wrapper != a.wrapper {
		return errors.New("effect preview lost its animation context")
	}
	ctx, err := a.index.lookupActor(a.wrapper.Actor())
	if err != nil {
		return err
	}
	if ctx != &a.context.association || a.index.byWrapper[a.wrapper] != ctx {
		return errors.New("effect preview lost its registered actor")
	}
	return nil
}

func (q previewQueries) IsRanged() (bool, error)      { return false, q.check() }
func (q previewQueries) DamageStates() (int32, error) { return 0, q.check() }
func (q previewQueries) DamageFraction() (float64, error) {
	return 0, errors.New("BaseModel cannot supply UnitSub damage")
}
func (q previewQueries) RandomFloat() (float32, error) {
	return 0, errors.New("animation path needs live GameCore ASyncRand")
}
func (q previewQueries) TextCallbackDisabled() (bool, error) {
	if e := q.check(); e != nil {
		return false, e
	}
	return q.p.scene.TextCallbackDisabled()
}

func (s *EffectPreviews) EnableTextReceiver() error {
	if s == nil || s.Assets == nil {
		return errors.New("text receiver has no active preview owner")
	}
	if s.receiverDisabled == nil {
		s.receiverDisabled = new(bool)
	}
	return nil
}

func (s *EffectPreviews) TextCallbackDisabled() (bool, error) {
	if s.receiverDisabled == nil {
		return false, errors.New("preview text receiver is absent")
	}
	return *s.receiverDisabled, nil
}

func (p *EffectPreview) bindAnimation(a *ordinaryEffectAnimation) presentation.UnitPathServices {
	q := previewQueries{p.scene.Tables, p}
	return presentation.UnitPathServices{
		Queries: q,
		SelectFrozen: func(id uint16) error {
			if e := q.check(); e != nil {
				return e
			}

			p.Selected = append(p.Selected, id)
			return nil
		},
		Command: func(cmd presentation.UnitTextCommand) error {
			if e := q.check(); e != nil {
				return e
			}
			trigger, err := ObserveAnimationTrigger(a.wrapper.Actor(), cmd)
			p.Commands = append(p.Commands, trigger)
			return err
		},
	}
}

func (s *EffectPreviews) Open(path string, rate, scale float32, attach *nap.CurrentAttachServices, observe func(presentation.CurrentKFCallObservation)) (*EffectPreview, error) {
	if s == nil || s.Assets == nil || s.current != nil {
		return nil, errors.New("effect preview requires an available asset owner")
	}
	p := &EffectPreview{scene: s, model: newOrdinaryEffectModel()}
	s.current = p
	m := p.model
	err := m.load(s.Assets.AcquireEffect, func(m *ordinaryEffectModel, path string) error {
		if s.Tables == nil {
			return errors.New("missing effect animation tables")
		}
		if s.index == nil {
			s.index = newAnimationAssociations()
		}
		return m.loadKFM(path, ordinaryEffectKFMConstruction{
			assets: s.Assets, index: s.index, body: (*nap.CurrentActor).BorrowBody, observation: &p.KFM,
			pageMax:             func() (int32, error) { return s.Pages, nil },
			setDefaultPageMax:   func(n int32) { s.Pages = n },
			initializeCallbacks: s.EnableTextReceiver,
			bindCalls:           p.bindAnimation,
		})
	}, path)
	if err != nil {
		return p, err
	}
	if m.root < 0 || m.origin == nil {
		return p, errors.New("ordinary effect has a NULL model root")
	}
	if err = m.finishLoadedModel(rate, s.Assets, attach); err != nil {
		return p, err
	}
	m.fields.TargetScale = scale
	if m.animation != nil {
		m.animation.wrapper.SetKFCallObserver(observe)
	}
	return p, nil
}

func (p *EffectPreview) BorrowMetadata() *nap.CurrentModelMetadata {
	if p == nil || p.scene.current != p || p.model.retiring || p.model.retired {
		return nil
	}
	return &p.model.metadata
}

func (p *EffectPreview) Asset() *nap.CurrentAsset { return p.model.asset }
func (p *EffectPreview) RootReference() (nap.CurrentAVReference, error) {
	if p.scene.current != p || p.model.root < 0 {
		return nap.CurrentAVReference{}, errors.New("effect preview has no root")
	}
	if p.model.animation != nil {
		return p.model.rootOwner.Borrow(), nil
	}
	return p.model.asset.RootReference()
}

func (p *EffectPreview) Actor() *nap.CurrentActor {
	if a := p.model.animation; a != nil && a.wrapper != nil {
		return a.wrapper.Actor()
	}
	return nil
}
func (p *EffectPreview) Start(path int32) error {
	if p.Actor() == nil {
		return errors.New("effect path requires a bound KFM")
	}
	return p.model.animation.start(path)
}

func (p *EffectPreview) Advance(delta float32) (float32, error) {
	m := p.model
	if p.scene.current != p || m.root < 0 {
		return 0, errors.New("effect preview cannot advance without a root")
	}
	if err := m.fields.AdvanceTime(delta); err != nil {
		return 0, err
	}
	if err := m.fields.AdvancePose(delta); err != nil {
		return 0, err
	}
	if err := m.pose(func() (bool, error) { return !m.fields.PoseEnabled(), nil }, nil, nil); err != nil {
		return 0, err
	}
	m.fields.FinishUpdate()
	return m.fields.PoseTime, m.tree.RefreshParentBounds(m.root, true)
}
func (p *EffectPreview) ReleaseRoot() error {
	s, m := p.scene, p.model
	if s.current != p || m.retired {
		return errors.New("effect preview already released")
	}
	if a := m.animation; a != nil {
		if a.bodyOutput != nil {
			if err := a.bodyOutput.ReleaseRoot(); err != nil {
				return err
			}
			a.bodyOutput = nil
		}
		if a.constructingWrapper != nil {
			if err := a.constructingWrapper.Destroy(); err != nil {
				return err
			}
			a.constructingWrapper = nil
		}
		if a.actorOutput != nil {
			if err := a.actorOutput.Destroy(); err != nil {
				return err
			}
			a.actorOutput = nil
		}
		if a.kfmOutput != nil {
			if err := a.kfmOutput.ReleaseRoot(); err != nil {
				return err
			}
			a.kfmOutput = nil
		}
	}
	err := m.retire(ordinaryEffectRetirement{
		releaseRoot: (*ordinaryEffectModel).releaseModelRoot,
		afterRoot: func(*ordinaryEffectModel) error {
			if s.index != nil && (len(s.index.byActor) != 0 || len(s.index.byWrapper) != 0) {
				return errors.New("preview retained an animation association after retirement")
			}
			s.current = nil
			return nil
		},
	})
	if err == nil {
		m.retired = true
	}
	return err
}
