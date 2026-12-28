package gfc

import "bonasusx5/internal/gfc/caption"

type LinkAddress struct{ Ordinal int32 }
type LinkEvent struct {
	Ordinal          int32
	Start, Count     int
	Target           string
	Literal          bool
	CallbackReported bool `json:",omitempty"`
}

func resolveStaticEditLink(i Input, old, now *Screen, a, b ScreenWidget, hover bool) (*ScreenEvent, error) {
	if hover || i.Alternate || i.Cell != nil || a.Kind != "MultilineText" || b.Kind != a.Kind || a.Text != b.Text || !sameWidgetBranch(old, now, a, b, false) {
		return nil, ErrRetiredScreenInput
	}
	doc := caption.PrepareLinks(b.Text)
	ordinal := i.Link.Ordinal
	if !doc.Enabled || ordinal < 0 || int64(ordinal) >= int64(len(doc.Links)) {
		return nil, ErrRetiredScreenInput
	}
	link := doc.Links[ordinal]
	if !link.Simple {
		return nil, ErrRetiredScreenInput
	}
	return &ScreenEvent{handle: now.handle, activation: now.activation, ID: now.ID,
		Name: b.Name, Link: &LinkEvent{Ordinal: ordinal, Start: link.Start, Count: link.Count, Target: link.Target, Literal: link.Literal}}, nil
}

func (i Input) LinkCurrent(frame *Frame) bool {
	if i.Link == nil || frame == nil {
		return false
	}
	e, err := frame.resolveScreenTarget(i, false)
	return err == nil && e != nil && e.Link != nil
}
