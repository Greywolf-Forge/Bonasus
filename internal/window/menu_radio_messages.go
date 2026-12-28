//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/gfc"
)

type menuRadioMessageRoute struct {
	runtime   *nativeControlMessageRuntime
	table     *nativeControlReceiver
	presenter *nativeControlReceiver
	radios    []*nativeControlReceiver
	leaders   *menuRadioTable
	panel     *nativeMessageBacking
}

func nativeAbsentControlPreprocessor(*gfc.ControlPendingLocalMessage) (uint32, error) {
	return 0, nil
}

func (route *menuRadioMessageRoute) radioPreprocess(message *gfc.ControlPendingLocalMessage) (uint32, error) {

	return route.baseTail(message)
}

func (route *menuRadioMessageRoute) baseTail(message *gfc.ControlPendingLocalMessage) (uint32, error) {

	for _, name := range []string{nativeUIToggleName, nativeCivButtonName, nativeLeaderButtonName, nativeMapButtonName, nativeModButtonName} {
		event, err := route.runtime.event(name)
		if err != nil {
			return 0, err
		}
		if message.Event == event {
			return 0, nil
		}
	}
	return 0, errors.New("native Control message receiver does not admit this event")
}

func (route *menuRadioMessageRoute) admitAction(index int) (bool, error) {
	if route == nil || index < 0 || index >= len(route.radios) {
		return false, errNativeMessageProfile
	}

	for _, receiver := range []*nativeControlReceiver{route.radios[index], route.table, route.presenter} {
		live, err := receiver.admit()
		if err != nil || !live {
			return live, err
		}
	}
	return true, nil
}

func (s *scene) bindMenuRadioMessages(scope *nativeSceneScope, outer, inner nodeRef, n *menuRadioTable, eventName string, peer *menuRadioMessageRoute) (*menuRadioMessageRoute, error) {
	if scope == nil || scope.window != s.w || !scope.live() || n == nil || n.table == nil || n.update == nil ||
		outer == nil || inner == nil || outer == inner {
		return nil, errNativeMessageProfile
	}
	if !s.checkNativeGuard() {
		return nil, s.err
	}
	outerID := uint64(s.integer(outer, "get_instance_id"))
	innerID := uint64(s.integer(inner, "get_instance_id"))

	for _, edge := range []struct {
		node   nodeRef
		parent uint64
	}{{outer, scope.rootID}, {inner, outerID}} {
		parent := s.nodeParent(edge.node)
		if parent == nil || uint64(s.integer(parent, "get_instance_id")) != edge.parent {
			return nil, errors.Join(s.err, errors.New("native menu message panels changed their authored parents"))
		}
	}
	if s.err != nil || scope.rootID == 0 || outerID == 0 || innerID == 0 || n.table.parentID != innerID {
		return nil, errors.Join(s.err, errNativeMessageProfile)
	}
	scope.keepNode(outerID)
	scope.keepNode(innerID)
	m, err := s.w.controlMessageRuntime()
	if err != nil {
		return nil, err
	}
	route := &menuRadioMessageRoute{runtime: m}
	var presenter, panel *nativeMessageBacking
	if peer == nil {
		route.presenter, err = m.newReceiver(scope, nativePreprocessorAbsent, nativeAbsentControlPreprocessor,
			func(message *gfc.ControlPendingLocalMessage) (uint32, error) {
				primary, e := m.event(eventName)
				if e != nil {
					return 0, e
				}
				leader, e := m.event(nativeLeaderButtonName)
				if e != nil {
					return 0, e
				}
				var records *menuRadioTable
				switch message.Event {
				case primary:
					if message.P[2] != 0 {
						return 0, errors.New("native menu keyboard presenter branch is not bound")
					}
					records = n
				case leader:
					if route.leaders == nil {
						return 0, errNativeMessageProfile
					}
					records = route.leaders
				default:
					return 0, errNativeMessageProfile
				}
				if records != nil {
					index := int64(message.P[1]) - 1
					if index < 0 || index >= int64(len(records.rows)) {
						return 0, errors.New("native menu message is outside its current record vector")
					}
					if records.update == nil {
						return 0, errNativeMessageProfile
					}
					if e := records.presentSelection(int(index), false); e != nil {
						return 0, e
					}
					if live, e := route.presenter.Current(); e != nil || !live {
						return 0, e
					}
				}
				return route.baseTail(message)
			})
		if err != nil {
			return nil, err
		}
		presenter, err = newNativeMessageBacking(nil, scope.rootID, "MENU_INTERFACE", route.presenter)
		if err != nil {
			return nil, err
		}
		panel, err = newNativeMessageBacking(presenter, outerID, "", nil)
		if err != nil {
			return nil, err
		}
		route.panel = panel
	} else {
		route.presenter = peer.presenter
		presenter, panel = peer.presenter.backing, peer.panel
		if panel == nil || panel.id != outerID || presenter.id != scope.rootID || peer.leaders != nil {
			return nil, errNativeMessageProfile
		}
	}
	column, err := newNativeMessageBacking(panel, innerID, "", nil)
	if err != nil {
		return nil, err
	}
	if peer != nil {
		peer.leaders = n
		n.table.afterRelease = append(n.table.afterRelease, func() {
			if peer.leaders == n {
				peer.leaders = nil
			}
			panel.children = slices.DeleteFunc(panel.children, func(child *nativeMessageBacking) bool { return child == column })
		})
	}
	route.table, err = m.newReceiver(n.table, nativePreprocessorAbsent, nativeAbsentControlPreprocessor,
		func(*gfc.ControlPendingLocalMessage) (uint32, error) {
			return 0, errors.New("native Table message keyboard receiver is not bound")
		})
	if err != nil {
		return nil, err
	}
	table, err := newNativeMessageBacking(column, n.table.rootID, "MenuRadioTable", route.table)
	if err != nil {
		return nil, err
	}
	relative, err := nativeRelativeMessagePath(table, presenter)
	if err != nil {
		return nil, err
	}
	presenterPath := "../" + relative
	key, err := m.event(nativeKeyDownName)
	if err != nil {
		return nil, err
	}
	toggle, err := m.event(nativeUIToggleName)
	if err != nil {
		return nil, err
	}
	response, err := m.event(eventName)
	if err != nil {
		return nil, err
	}
	for i, id := range n.ids {
		radio, e := m.newReceiver(n.table, nativePreprocessorAbsent, route.radioPreprocess, route.baseTail)
		if e != nil {
			return nil, e
		}
		if _, e = newNativeMessageBacking(table, id, fmt.Sprintf("RadioChoice%d", i+1), radio); e != nil {
			return nil, e
		}
		if peer == nil {
			for _, code := range []uint32{0xff52, 0xff54, 0xff09} {
				radio.maps = append(radio.maps, &gfc.ControlMessageMap{Flags: 0x0447eb1a, Path: "..",
					Pattern: gfc.ControlPendingLocalMessage{Event: key, P: [6]uint32{code}}})
			}
		}
		choice := uint32(i + 1)
		toggleMap := &gfc.ControlMessageMap{Flags: 0x04000002, Path: presenterPath,
			Pattern: gfc.ControlPendingLocalMessage{Event: toggle, P: [6]uint32{choice}},
			Output:  gfc.ControlPendingLocalMessage{Event: response, P: [6]uint32{0, choice}}}

		if peer == nil && eventName != nativeModButtonName {
			enterMap := &gfc.ControlMessageMap{Flags: 0x0c400000, Path: presenterPath,
				Pattern: gfc.ControlPendingLocalMessage{Event: key, P: [6]uint32{0xff0d, 0}},
				Output:  gfc.ControlPendingLocalMessage{Event: response, P: [6]uint32{0, choice, 0xff0d}}}

			if eventName == nativeMapButtonName {
				radio.maps = append(radio.maps, enterMap, toggleMap)
			} else {
				radio.maps = append(radio.maps, toggleMap, enterMap)
			}
		} else {
			radio.maps = append(radio.maps, toggleMap)
		}
		route.radios = append(route.radios, radio)
		if live, e := route.admitAction(i); e != nil || !live {
			return nil, errors.Join(e, errNativeMessageProfile)
		}
	}
	return route, nil
}
