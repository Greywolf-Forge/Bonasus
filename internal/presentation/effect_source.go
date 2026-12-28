package presentation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync/atomic"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/async"
	"bonasusx5/internal/nap"
)

type EffectModel struct {
	ID                int
	Type, Path        string
	Scale, UpdateRate float32
	Projectile        bool
	Issue             string       `json:",omitempty"`
	Asset             *EffectAsset `json:",omitempty"`
}

type EffectSource struct {
	inline                                   *nap.InlineRig
	Rigid                                    *nap.InlineRig     `json:"-"`
	RigidIssue                               string             `json:",omitempty"`
	Systems                                  []ParticleTemplate `json:"-"`
	Source                                   assets.Source
	SHA256, Version                          string
	Records, Walked, DeclaredParticleSystems uint32
	Issue                                    string             `json:",omitempty"`
	Data                                     []byte             `json:"-"`
	Walk                                     *nap.NIFRecordWalk `json:"-"`
}

type EffectAsset struct {
	path   string
	ready  chan struct{}
	source atomic.Pointer[EffectSource]
}

func (a *EffectAsset) Source() *EffectSource {
	if a == nil {
		return nil
	}
	return a.source.Load()
}

func (a *EffectAsset) Ready() <-chan struct{} { return a.ready }

func (a *EffectAsset) publish(s *EffectSource) {
	a.source.Store(s)
	close(a.ready)
}

func (a *EffectAsset) closeUnopened() {
	a.publish(&EffectSource{Issue: "effect asset session closed before acquisition"})
}

func (a *EffectAsset) MarshalJSON() ([]byte, error) { return json.Marshal(a.Source()) }

type EffectAssets struct {
	files      map[string]*EffectAsset
	queue      *async.Inbox[*EffectAsset]
	stop, done chan struct{}
}

func NewEffectAssets(c *assets.Catalog) *EffectAssets {
	a := &EffectAssets{files: make(map[string]*EffectAsset), queue: async.NewInbox[*EffectAsset](), stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(a.done)
		for {
			select {
			case <-a.stop:
				return
			case <-a.queue.Ready():
				for _, f := range a.queue.Take() {
					select {
					case <-a.stop:
						return
					default:
					}
					state := &EffectSource{}
					if err := state.read(c, f.path); err != nil {
						state.Issue = err.Error()
					}
					f.publish(state)
				}
			}
		}
	}()
	return a
}

func (a *EffectAssets) Get(path string) *EffectAsset {
	if f := a.files[path]; f != nil {
		return f
	}
	f := &EffectAsset{path: path, ready: make(chan struct{})}
	if a.files == nil {
		f.closeUnopened()
		return f
	}
	a.files[path] = f
	a.queue.Post(f)
	return f
}

func (a *EffectAssets) Close() {
	if a.files == nil {
		return
	}
	close(a.stop)
	<-a.done

	for _, f := range a.files {
		if f.Source() == nil {
			f.closeUnopened()
		}
	}
	a.files = nil
}

func (s *EffectSource) read(c *assets.Catalog, path string) error {
	f, src, err := c.Open(path)
	if err != nil {
		return err
	}
	s.Source = src
	data, err := io.ReadAll(f)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if int64(len(data)) != src.Size {
		return io.ErrUnexpectedEOF
	}
	s.Data = data
	sum := sha256.Sum256(data)
	s.SHA256 = hex.EncodeToString(sum[:])
	h, err := nap.DecodeNIFContainerHeader(data)
	if err != nil {
		return fmt.Errorf("%s: %w", src.Path, err)
	}
	if err := s.prepareHeader(h); err != nil {
		return err
	}
	walk, err := nap.WalkNIFRecords(data, h)
	if err != nil {
		return fmt.Errorf("%s: %w", src.Path, err)
	}
	return s.prepareDecodedRecords(data, h, &walk, false)
}

func (s *EffectSource) prepareDecoded(data []byte, h nap.NIFContainerHeader, walk *nap.NIFRecordWalk, detached ...int32) error {
	if walk == nil {
		return errors.New("particle SOURCE has no decoded record owner")
	}
	if err := s.prepareHeader(h); err != nil {
		return err
	}
	return s.prepareDecodedRecords(data, h, walk, true, detached...)
}

func (s *EffectSource) prepareHeader(h nap.NIFContainerHeader) error {
	s.DeclaredParticleSystems = 0
	s.Version = h.Version
	s.Records = h.RecordCount
	types, err := h.OrderedRecordTypes()
	if err != nil {
		return err
	}
	for _, typ := range types {
		if typ == "NiParticleSystem" || typ == "NiMeshParticleSystem" {
			s.DeclaredParticleSystems++
		}
	}
	return nil
}

func (s *EffectSource) prepareDecodedRecords(data []byte, h nap.NIFContainerHeader, walk *nap.NIFRecordWalk, physical bool, detached ...int32) error {
	s.Data, s.Walk = data, walk
	s.Walked = uint32(len(walk.Records))
	var err error
	s.Systems, err = particleTemplates(walk, physical, detached...)
	if err != nil {
		return err
	}
	materials := map[int32]*nap.InlineMaterial{}
	textures := map[int32]*nap.InlineTexture{}
	for i := range s.Systems {
		sys := &s.Systems[i]
		if sys.DrawIssue == "" {
			if err := sys.bindDraw(data, h, walk, materials, textures); err != nil {
				sys.DrawIssue = err.Error()
			}
		}
	}
	s.Rigid, err = nap.PrepareInlineRig(data, h, *walk)
	if err != nil {
		s.RigidIssue = err.Error()
	}
	s.inline, err = s.Rigid.IncludeProperties(*walk, materials, textures)
	if s.Rigid != nil {
		s.Rigid = s.inline
	}
	if err != nil {
		for i := range s.Systems {
			if s.Systems[i].material != nil || s.Systems[i].texture != nil {
				s.Systems[i].DrawIssue = err.Error()
			}
		}
	}
	return nil
}
