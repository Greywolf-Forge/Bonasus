//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gfc"
)

const (
	nativeKeyDownName      = "GFC_Input_Keyboard_Message_OnKeyDown"
	nativeUIToggleName     = "GFC_Control_Button_Message_OnUIToggle"
	nativeCivButtonName    = "FxsGCSSCivButton"
	nativeLeaderButtonName = "FxsGCSSLeaderButton"
	nativeMapButtonName    = "FxsGMapSSMapButton"
	nativeModButtonName    = "FxsGModSSModButton"
)

var (
	errNativeMessageProfile = errors.New("native Control message profile is not bound")
	errNativeMessageFilters = errors.New("native manager filter transport is not bound")
	errNativeMessagePayload = errors.New("native Control pointer payload is not bound")
)

type nativeMessageOwner interface {
	messageCurrent() (bool, error)
	retainMessageTarget() error
	releaseMessageTarget() error
}

type nativePreprocessorState uint8

const (
	nativePreprocessorUnknown nativePreprocessorState = iota

	nativePreprocessorAbsent
)

type nativeControlMessageRuntime struct {
	window          *Window
	contextProperty managerContextProperty
	properties      gfc.PropertyIDs
	filters         *gfc.ManagerFiltersFor[*nativeControlReceiver]
	receivers       map[*nativeControlReceiver]struct{}
	ready           bool
	closing         bool
	closed          bool
	walks           uint64
}

func (w *Window) controlMessageRuntime() (*nativeControlMessageRuntime, error) {
	if err := w.check(); err != nil {
		return nil, err
	}
	if w.nativeMessages != nil {
		if !w.nativeMessages.ready || w.nativeMessages.closing || w.nativeMessages.closed {
			return nil, errNativeMessageProfile
		}
		return w.nativeMessages, nil
	}
	filters, err := gfc.NewManagerFiltersFor[*nativeControlReceiver](0)
	if err != nil {
		return nil, err
	}
	m := &nativeControlMessageRuntime{window: w, filters: filters, receivers: make(map[*nativeControlReceiver]struct{})}
	for _, name := range []string{nativeKeyDownName, nativeUIToggleName, nativeCivButtonName, nativeLeaderButtonName, nativeMapButtonName, nativeModButtonName} {
		if _, err := m.properties.RegisterVoid(name); err != nil {
			return nil, err
		}
	}
	if err := gfc.RegisterControlPropertyDeclarations(&m.properties); err != nil {
		return nil, err
	}
	if err := gfc.RegisterControlContextClasses(&m.properties); err != nil {
		return nil, err
	}
	m.contextProperty.manager = m
	m.ready = true
	w.nativeMessages = m
	return m, nil
}

func (m *nativeControlMessageRuntime) event(name string) (uint16, error) {
	return m.propertyWord(name)
}

func (m *nativeControlMessageRuntime) propertyWord(name string) (uint16, error) {
	if m == nil || !m.ready || m.closing || m.closed {
		return 0, errNativeMessageProfile
	}
	var id uint16
	if !m.properties.Lookup(name, &id) {
		return 0, fmt.Errorf("native property is not registered: %s", name)
	}
	return id, nil
}

type nativeControlReceiver struct {
	runtime          *nativeControlMessageRuntime
	owner            nativeMessageOwner
	backing          *nativeMessageBacking
	activityProperty activityContextProperty
	maps             []*gfc.ControlMessageMap
	preprocessor     nativePreprocessorState
	v108             func(*gfc.ControlPendingLocalMessage) (uint32, error)
	v114             func(*gfc.ControlPendingLocalMessage) (uint32, error)
	holds            int
	retired          bool
}

func (m *nativeControlMessageRuntime) newReceiver(owner nativeMessageOwner, state nativePreprocessorState,
	v108, v114 func(*gfc.ControlPendingLocalMessage) (uint32, error)) (*nativeControlReceiver, error) {
	if m == nil || !m.ready || m.closing || m.closed || m.filters == nil || owner == nil ||
		state != nativePreprocessorAbsent || v108 == nil || v114 == nil {
		return nil, errNativeMessageProfile
	}
	live, err := owner.messageCurrent()
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, errNativeMessageProfile
	}
	r := &nativeControlReceiver{runtime: m, owner: owner, preprocessor: state, v108: v108, v114: v114}
	m.receivers[r] = struct{}{}
	return r, nil
}

func (r *nativeControlReceiver) Current() (bool, error) {
	if r == nil || r.retired {
		return false, nil
	}
	if r.runtime == nil || !r.runtime.ready || r.runtime.closing || r.runtime.closed || r.owner == nil {
		return false, errNativeMessageProfile
	}
	if _, found := r.runtime.receivers[r]; !found {
		return false, errNativeMessageProfile
	}
	return r.owner.messageCurrent()
}

func (r *nativeControlReceiver) admit() (bool, error) {
	live, err := r.Current()
	if err != nil || !live {
		return live, err
	}
	if r.runtime.filters == nil || r.backing == nil || r.backing.receiver != r ||
		r.preprocessor != nativePreprocessorAbsent || r.v108 == nil || r.v114 == nil {
		return false, errNativeMessageProfile
	}
	if r.runtime.filters.Len() != 0 {
		return false, errNativeMessageFilters
	}
	for _, name := range []string{nativeKeyDownName, nativeUIToggleName, nativeCivButtonName, nativeLeaderButtonName, nativeMapButtonName, nativeModButtonName} {
		if _, err := r.runtime.event(name); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (r *nativeControlReceiver) Retain() error {
	live, err := r.Current()
	if err != nil {
		return err
	}
	if !live {
		return errNativeMessageHold
	}
	if err := r.owner.retainMessageTarget(); err != nil {
		return err
	}
	r.holds++
	return nil
}

func (r *nativeControlReceiver) Release() error {
	if r == nil || r.holds == 0 || r.owner == nil {
		return errNativeMessageRelease
	}
	r.holds--
	err := r.owner.releaseMessageTarget()
	r.forgetIfReleased()
	return err
}

func (r *nativeControlReceiver) forgetIfReleased() {
	if r.retired && r.holds == 0 {
		delete(r.runtime.receivers, r)
	}
}

func (r *nativeControlReceiver) retire() (err error) {
	if r == nil || r.retired {
		return nil
	}
	r.retired = true
	records := r.maps
	r.maps = nil
	for _, record := range records {
		if record != nil && record.CachedTarget != nil {
			err = errors.Join(err, record.CachedTarget.Release())
			record.CachedTarget = nil
		}
	}
	r.forgetIfReleased()
	return err
}

func (w *Window) retireNativeMessageOwner(owner nativeMessageOwner) (err error) {
	m := w.nativeMessages
	if m == nil {
		return nil
	}
	var found []*nativeControlReceiver
	for r := range m.receivers {
		if r.owner == owner {
			found = append(found, r)
		}
	}
	for _, r := range found {
		err = errors.Join(err, r.retire())
	}
	return err
}

func (w *Window) closeNativeControlMessages() (err error) {
	m := w.nativeMessages
	if m == nil {
		return nil
	}
	m.closing = true
	drain := w.withNativeCall(func() {
		var found []*nativeControlReceiver
		for r := range m.receivers {
			found = append(found, r)
		}
		for _, r := range found {
			err = errors.Join(err, r.retire())
		}
		m.closed = true
	})
	return errors.Join(err, drain)
}

func (w *Window) hasNativeMessageHolds() bool {
	if m := w.nativeMessages; m != nil {
		for r := range m.receivers {
			if r.holds != 0 {
				return true
			}
		}
	}
	for _, d := range w.nativeTables {
		if d.messageHolds != 0 {
			return true
		}
	}
	for _, o := range w.nativeSceneScopes {
		if o.messageHolds != 0 {
			return true
		}
	}
	return false
}

func (r *nativeControlReceiver) MessageMapCount() int { return len(r.maps) }
func (r *nativeControlReceiver) MessageMapAt(i int) *gfc.ControlMessageMap {
	if i < 0 || i >= len(r.maps) {
		return nil
	}
	return r.maps[i]
}

func (r *nativeControlReceiver) ResolveMessageMapTarget(path string) (gfc.ControlMessageMapTarget, error) {
	live, err := r.Current()
	if err != nil || !live {
		return nil, err
	}
	node := r.backing.resolve(path)
	if node == nil || node.receiver == nil {
		return nil, nil
	}
	target := node.receiver
	if target.runtime != r.runtime {
		return nil, errNativeMessageProfile
	}
	live, err = target.Current()
	if err != nil || !live {
		return nil, err
	}
	return target, nil
}

func (*nativeControlReceiver) RetainMessageMapPayload(uint32) error { return errNativeMessagePayload }
func (*nativeControlReceiver) ReleasePendingLocalPayload(uint32) error {
	return errNativeMessagePayload
}

func (r *nativeControlReceiver) PreprocessControlMessage(message *gfc.ControlPendingLocalMessage) (uint32, error) {
	live, err := r.admit()
	if err != nil || !live {
		return 0, err
	}
	return r.v108(message)
}

func (r *nativeControlReceiver) ReceiveControlMessage(message *gfc.ControlPendingLocalMessage) (uint32, error) {
	live, err := r.admit()
	if err != nil || !live {
		return 0, err
	}
	return r.v114(message)
}

func (r *nativeControlReceiver) SendControlMessage(message *gfc.ControlPendingLocalMessage) (value uint32, err error) {
	if message == nil {
		return 0, errNativeMessageProfile
	}
	live, err := r.admit()
	if err != nil || !live {
		return 0, err
	}
	if message.Flags&0x3ffff != 0 && !r.typedKeyFocus(message) {
		return 0, errNativeMessagePayload
	}
	drain := r.runtime.window.withNativeCall(func() {
		r.runtime.walks++
		value, _, err = r.runtime.filters.Walk(r, gfc.ManagerFilterHooksFor[*nativeControlReceiver]{
			Current: r.Current,
			Fallback: func() (uint32, error) {
				result, e := gfc.ApplyControlMessageFallback(r, message)
				return result.Value, e
			},
		})
	})
	_, after := r.Current()
	return value, errors.Join(err, drain, after)
}

func (r *nativeControlReceiver) UIToggleEvent() (uint16, error) {
	return r.runtime.event(nativeUIToggleName)
}

func (r *nativeControlReceiver) sendUIToggle(choice int32) (out gfc.ControlUIToggleResult, err error) {
	live, err := r.admit()
	if err != nil || !live {
		return out, err
	}
	drain := r.runtime.window.withNativeCall(func() {
		out, err = gfc.SendControlUIToggle(r, choice)
	})
	live, after := r.Current()
	err = errors.Join(err, drain, after)
	out.Completed = out.Completed && live && err == nil
	return out, err
}
