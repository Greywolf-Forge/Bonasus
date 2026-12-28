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
		if prepared && child == nil && host.IsolatePreparationRefusal != nil {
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
	if err = s.UpdateAndParents(out.Target, CurrentUpdate{VisitHidden: true, Controllers: true}); err != nil {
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
	return out, nil
}

func (s *CurrentTree) Attachments() []CurrentAttachment {
	return append([]CurrentAttachment(nil), s.attachments...)
}
