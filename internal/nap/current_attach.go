// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type CurrentAttachInfo struct {
	ID    int
	Path  string
	Valid bool
}
type CurrentAttachServices struct {
	Resolve func(name string) (CurrentAttachInfo, error)
	Load    func(tree *CurrentTree, path string) (*CurrentImport, error)

	Acquire         func(tree *CurrentTree, path string) (*CurrentImport, AssetRef, error)
	Scale           func(id int) (float32, bool, error)
	EffectsDisabled func() (bool, error)

	IsolatePreparationRefusal func(CurrentAttachPreparationRefusal) (bool, error)
}
type CurrentAttachment struct {
	Target, Root int
	Info         CurrentAttachInfo

	Origin    *CurrentImport
	Reference AssetRef
	Ignored   string
	Omitted   bool
}

func (a *CurrentAssets) AcquireAttachment(tree *CurrentTree, path string) (*CurrentImport, AssetRef, error) {
	if a == nil {
		return nil, AssetRef{}, errors.New("ATTACH lacks the canonical asset owner")
	}
	asset, err := a.Acquire(path, 0x24)
	if err != nil {
		return nil, AssetRef{}, err
	}
	if asset == nil || asset.Origin == nil {
		return nil, AssetRef{}, errors.New("ATTACH acquired no physical import")
	}
	origin, err := tree.AdoptCurrent(asset.Origin)
	if err != nil {
		return asset.Origin, asset.Reference, err
	}
	return origin, asset.Reference, nil
}

func (s *CurrentTree) AttachMetadata(body int, token string, host *CurrentAttachServices) (CurrentAttachment, error) {
	return s.attachMetadata(body, token, host, nil)
}

func (s *CurrentTree) attachMetadata(body int, token string, host *CurrentAttachServices, modelAttachments *[]CurrentAttachment) (out CurrentAttachment, err error) {
	out = CurrentAttachment{Target: -1, Root: -1}
	if !s.valid(body) {
		out.Ignored = "ATTACH has no BODY"
		return out, nil
	}
	if len(token) >= 256 {
		return out, errors.New("ATTACH exceeds the original 256-byte parser buffer")
	}
	first := strings.IndexByte(token, ':')
	second := -1
	if first >= 0 {
		if at := strings.IndexByte(token[first+1:], ':'); at >= 0 {
			second = first + 1 + at
		}
	}
	if first < 0 || second < 0 {
		out.Ignored = "malformed ATTACH token"
		return out, nil
	}

	target, name := token[first+1:second], token[second+1:]
	out.Target = s.Find(body, target)
	if out.Target < 0 {
		out.Ignored = "ATTACH target not found: " + target
		return out, nil
	}
	if !s.IsNode(out.Target) {
		out.Ignored = "ATTACH target is not a NiNode: " + target
		return out, nil
	}
	return s.attachAt(body, out, token, name, host, modelAttachments, false)
}

func (m *CurrentModelMetadata) AttachAnimation(body *CurrentImport, socket CurrentAVReference, name string, host *CurrentAttachServices) (CurrentAttachment, error) {
	out := CurrentAttachment{Root: -1, Target: -1}
	if m == nil || body == nil || body.extensionReport == nil || body.tree == nil {
		return out, errors.New("EFFECT attachment requires an extended model owner")
	}
	s, target, err := socket.Resolve()
	if err != nil {
		return out, err
	}
	if s != body.tree || m.state.CurrentTree != nil && m.state.CurrentTree != s || !s.IsNode(target) {
		return out, errors.New("EFFECT attachment requires this model's NiNode")
	}
	root := target
	for left := len(s.nodes); left > 0 && s.valid(root) && root != body.root; left-- {
		root = s.nodes[root].parent
	}
	if root != body.root || !s.valid(root) || s.nodes[root].origin != body {
		return out, errors.New("EFFECT attachment target is outside the live body")
	}
	out.Target = target
	out, err = s.attachAt(root, out, "", name, host, &m.attachments, true)
	if err == nil && out.Ignored != "" {
		body.extensionReport(fmt.Sprintf("EFFECT %q has no matching EffectInfo or AttachableInfo", name))
	}
	return out, err
}

func (s *CurrentTree) attachAt(body int, dst CurrentAttachment, token, name string, host *CurrentAttachServices, modelAttachments *[]CurrentAttachment, animated bool) (out CurrentAttachment, err error) {
	out = dst
	if host == nil || host.Resolve == nil || (host.Load == nil && host.Acquire == nil) || host.Scale == nil || host.EffectsDisabled == nil {
		return out, errors.New("ATTACH lacks its active owner services")
	}
	info, err := host.Resolve(name)
	if err != nil {
		return out, err
	}
	out.Info = info
	if !info.Valid {
		out.Ignored = "ATTACH info not found: " + name
		return out, nil
	}
	if animated {
		for _, prior := range *modelAttachments {
			if prior.Target != out.Target || prior.Info.ID != info.ID {
				continue
			}
			if prior.Info.Path != info.Path || prior.Origin == nil || prior.Origin.tree != s ||
				!s.valid(prior.Root) || s.nodes[prior.Root].origin != prior.Origin || s.nodes[prior.Root].parent != out.Target {
				return out, errors.New("EFFECT lost its previously acquired attachment")
			}
			return prior, nil
		}
	}
	prepared := host.Acquire != nil
	boundary := s.captureAttachPreparationBoundary(body, out.Target)
	var child *CurrentImport
	var reference AssetRef
	if prepared {
		child, reference, err = host.Acquire(s, info.Path)
	} else {
		child, err = host.Load(s, info.Path)
	}
	var output *CurrentAVSlot
	pendingClear := false
	if prepared && child != nil {

		output = child.sourceRoot
		if output == nil || output.Borrow().IsNull() {
			return out, errors.Join(err, unsupportedCurrent("ATTACH canonical acquisition has no physical output owner"))
		}
		defer func() {
			if err != nil {

				err = abandonCurrentAssetSlots(err, pendingClear, output)
			}
		}()
	}
	if err != nil {
		if !animated && prepared && child == nil && host.IsolatePreparationRefusal != nil {
			omitted, observationErr := s.isolateAttachPreparation(boundary, body, token, out, err, host.IsolatePreparationRefusal)
			if observationErr != nil {
				return out, errors.Join(err, observationErr)
			}
			if omitted {
				out.Omitted = true
				return out, nil
			}
		}
		return out, err
	}
	if child == nil || child.tree != s {
		return out, errors.New("ATTACH loaded a foreign CURRENT owner")
	}
	if !prepared {
		if err = child.Prepare(); err != nil {
			return out, err
		}
	}
	scale, valid, err := host.Scale(info.ID)
	if err != nil {
		return out, err
	}
	if !valid {
		return out, fmt.Errorf("ATTACH info %d disappeared after Prepare", info.ID)
	}
	local, err := s.Local(child.root)
	if err != nil {
		return out, err
	}
	local.Scale = math.Float32frombits(math.Float32bits(scale) & 0x7fffffff)
	if err = s.SetLocal(child.root, local); err != nil {
		return out, err
	}
	if err = s.Attach(out.Target, child.root, false); err != nil {
		return out, err
	}
	updateRoot := out.Target
	if animated {

		updateRoot = child.root
		if err = s.PrepareUnitProperties(updateRoot); err != nil {
			return out, err
		}
		if err = s.RefreshLightScopes(updateRoot); err != nil {
			return out, err
		}
		if err = s.PrepareUnitBoundAlpha(updateRoot); err != nil {
			return out, err
		}
	}
	if err = s.UpdateAndParents(updateRoot, CurrentUpdate{VisitHidden: true, Controllers: !animated}); err != nil {
		return out, err
	}
	disabled, err := host.EffectsDisabled()
	if err != nil {
		return out, err
	}
	if err = s.Hide(child.root, disabled); err != nil {
		return out, err
	}
	out.Root = child.root
	out.Origin, out.Reference = child, reference
	if modelAttachments != nil {
		*modelAttachments = append(*modelAttachments, out)
	}
	s.attachments = append(s.attachments, out)
	if output != nil {

		pendingClear = true
		if err = output.Clear(); err != nil {
			return out, err
		}
	}
	if animated {
		s.nodes[body].origin.extensionReport(fmt.Sprintf("Bonasus extension resolved animation EFFECT %q as AttachableInfo %d at target %d (%s)", name, info.ID, out.Target, info.Path))
	}
	return out, nil
}

func (s *CurrentTree) Attachments() []CurrentAttachment {
	return append([]CurrentAttachment(nil), s.attachments...)
}
