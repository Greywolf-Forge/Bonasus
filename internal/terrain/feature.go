package terrain

import (
	"bonasusx5/internal/nap"
	"errors"
	"iter"
	"math"
	"slices"
)

type FeatureOperation int

const (
	FeatureVisibility FeatureOperation = iota + 1
	FeatureAddModel
	FeatureSetTexture
)

type FeatureEdit struct {
	Operation   FeatureOperation
	Node, Asset string
	Visible     bool
}

type FeatureEdits struct{ rows []FeatureEdit }

func NewFeatureEdits(ops []FeatureEdit) FeatureEdits { return FeatureEdits{slices.Clone(ops)} }
func (e FeatureEdits) Len() int                      { return len(e.rows) }
func (e FeatureEdits) All() iter.Seq[FeatureEdit]    { return slices.Values(e.rows) }

type FeatureInstance struct {
	RenderPriority       int32
	Serial, Revision     uint64
	At                   ArtPoint
	Root                 [3]float32
	Model                ArtModel
	Scale                float32
	Type, Variety, Light int
	Edits                FeatureEdits
}

func (r FeatureInstance) Transform() nap.ActorTransform {
	return nap.ActorTransform{Point: r.Root, Scale: r.Scale, Yaw: -float32(r.Model.Rotation) * math.Pi / 2}
}

func (r FeatureInstance) ModelTree(load func(string) (*nap.Rig, error)) (*nap.ModelTree, error) {
	rig, err := load(r.Model.Path)
	if err != nil {
		return nil, err
	}
	tree, err := nap.NewModelTree(rig, r.Model.Path)
	if err != nil {
		return nil, err
	}
	tree.PlaceAtOrigin()
	for edit := range r.Edits.All() {
		switch edit.Operation {
		case FeatureVisibility:
			tree.SetVisible(edit.Node, edit.Visible)
		case FeatureAddModel:
			err = tree.Attach(edit.Node, edit.Asset, load)
		case FeatureSetTexture:
			err = tree.SetLastChildTexture(edit.Node, edit.Asset)
		default:
			return nil, errors.New("unknown feature mutation")
		}
		if err != nil {
			return nil, err
		}
	}
	return tree, nil
}

func (s *Surface) WithFeatures(rows []FeatureInstance) *Surface {
	v := *s
	v.features = nil
	for _, r := range rows {

		if _, valid := s.fog.AtPlot(r.At.X, r.At.Y); valid {
			v.features = append(v.features, r)
		}
	}
	return &v
}
func (s *Surface) Features() []FeatureInstance { return slices.Clone(s.features) }
