//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"runtime/cgo"
	"slices"
)

var errNativeSceneScopeRetired = errors.New("native scene scope retired")

type nativeSceneScope struct {
	window       *Window
	rootID       uint64
	ownedNodes   []uint64
	bindings     []cgo.Handle
	tables       []*nativeTable
	menuScrolls  *DialogTree
	preview      *menuBackdrop
	messageHolds int
	retired      bool
	released     bool
	closing      bool
	closePending bool
	closeQueued  bool
	err          error
}

func (w *Window) newNativeSceneScope() *nativeSceneScope {
	o := &nativeSceneScope{window: w}
	w.nativeSceneScopes = append(w.nativeSceneScopes, o)
	return o
}

func (o *nativeSceneScope) live() bool {
	return o != nil && !o.retired && !o.released && !o.closing
}

func (o *nativeSceneScope) messageCurrent() (bool, error) {
	if !o.live() {
		return false, nil
	}
	err := errors.Join(o.window.check(), o.err, o.window.guiFailure, o.window.drawFailure)
	return err == nil, err
}

func (o *nativeSceneScope) guard() error {
	live, err := o.messageCurrent()
	if err != nil {
		return err
	}
	if !live {
		return errNativeSceneScopeRetired
	}
	return nil
}

func (o *nativeSceneScope) keepNode(id uint64) {
	if !o.released && !o.closing && id != 0 && !slices.Contains(o.ownedNodes, id) {
		o.ownedNodes = append(o.ownedNodes, id)
	}
}

func (o *nativeSceneScope) keepChild(id, _ uint64) { o.keepNode(id) }

func (o *nativeSceneScope) dependOnTable(d *nativeTable) error {
	if d == nil || d.window != o.window || !o.live() {
		return errors.New("native scene scope has no current child Table")
	}
	if slices.Contains(o.tables, d) {
		return nil
	}
	o.tables = append(o.tables, d)
	if !d.released {
		d.afterRelease = append(d.afterRelease, o.queueCloseIfReady)
	}
	return o.window.withNativeCall(o.queueCloseIfReady)
}

func (o *nativeSceneScope) retainMessageTarget() error {
	live, err := o.messageCurrent()
	if err != nil {
		return err
	}
	if !live {
		return errNativeMessageHold
	}
	o.messageHolds++
	return nil
}

func (o *nativeSceneScope) releaseMessageTarget() error {
	if o == nil || o.messageHolds == 0 {
		return errNativeMessageRelease
	}
	o.messageHolds--
	if err := o.window.check(); err != nil {
		return err
	}
	return o.window.withNativeCall(o.queueCloseIfReady)
}

func (o *nativeSceneScope) Close() (err error) {
	if o == nil || o.released || o.closing {
		return nil
	}
	if err = o.window.check(); err != nil {
		return err
	}
	drain := o.window.withNativeCall(func() {
		wasLive := o.live()
		o.retired, o.closePending = true, true

		o.err = errors.Join(o.err, o.window.retireNativeMessageOwner(o))
		for _, d := range o.tables {
			o.err = errors.Join(o.err, d.Close())
		}
		o.queueCloseIfReady()
		o.window.retireAttachedSliderRoot(nil)
		if wasLive && o.rootID != 0 {
			read := scene{w: o.window}
			if root := read.objectByID(o.rootID); root != nil {
				read.set(root, "hide")
			}
			o.err = errors.Join(o.err, read.err)
		}
		err = o.err
	})
	return errors.Join(err, drain)
}

func (o *nativeSceneScope) queueCloseIfReady() {
	if !o.closePending || o.closeQueued || o.released || o.closing || o.messageHolds != 0 {
		return
	}
	for _, d := range o.tables {
		if !d.released {
			return
		}
	}
	o.closeQueued = true
	o.window.nativeRetirements = append(o.window.nativeRetirements, o)
}

func (o *nativeSceneScope) finishNativeRetirement() error {
	o.closeQueued = false
	if !o.closePending || o.released || o.closing || o.messageHolds != 0 {
		return nil
	}
	for _, d := range o.tables {
		if !d.released {
			return nil
		}
	}
	o.closing = true
	defer func() { o.closing = false }()
	if o.preview != nil {
		o.preview.release(o.window)
		o.preview = nil
	}
	var lookupErr, destroyErr error
	destroy := func(id uint64) {
		if id == 0 {
			return
		}
		read := scene{w: o.window}
		if n := read.objectByID(id); n != nil {
			destroyErr = errors.Join(destroyErr, o.window.destroySceneNode(n))
		}
		lookupErr = errors.Join(lookupErr, read.err)
	}

	for i := len(o.ownedNodes) - 1; i >= 0; i-- {
		if id := o.ownedNodes[i]; id != o.rootID {
			destroy(id)
		}
	}
	destroy(o.rootID)
	if t := o.menuScrolls; t != nil {
		for _, v := range t.menuScrolls {
			destroyErr = errors.Join(destroyErr, v.client.closeChildren(o.window))
		}
		for _, h := range t.textSignals {
			h.Delete()
		}
		o.menuScrolls = nil
	}
	if lookupErr != nil {
		return errors.Join(o.err, lookupErr, destroyErr)
	}
	for _, h := range o.bindings {
		h.Delete()
	}
	o.bindings, o.ownedNodes, o.tables = nil, nil, nil
	o.released, o.closePending = true, false
	o.window.nativeSceneScopes = slices.DeleteFunc(o.window.nativeSceneScopes, func(v *nativeSceneScope) bool { return v == o })
	return errors.Join(o.err, destroyErr)
}

func (w *Window) closeNativeSceneScopes() (err error) {
	for _, o := range slices.Clone(w.nativeSceneScopes) {
		err = errors.Join(err, o.Close())
	}
	return err
}

func (s *scene) retainSignalEmitter(n nodeRef) {
	if s.err != nil || s.retainChild == nil {
		return
	}
	read := scene{w: s.w}
	id := uint64(read.integer(n, "get_instance_id"))
	if read.err == nil && id == 0 {
		read.err = errors.New("native signal emitter has no actual identity")
	}
	if read.err == nil {
		s.retainChild(id, 0)
	}
	s.err = errors.Join(s.err, read.err)
}
