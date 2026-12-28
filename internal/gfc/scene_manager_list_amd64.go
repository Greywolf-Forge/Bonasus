// SPDX-License-Identifier: MIT
package gfc

import "errors"

type sceneManagerList struct {
	head, tail  any
	count       uint32
	kind        sceneManagerListKind
	dispatch    sceneManagerListDispatch
	constructed bool
	closeCall   *sceneManagerListCloseCall
}

type sceneManagerListKind uint8

const (
	sceneManagerList24 sceneManagerListKind = iota
	sceneManagerList34
)

type sceneManagerListDispatch uint8

const (
	sceneList24Constructed sceneManagerListDispatch = iota
	sceneList34Constructed
	sceneList24Clearing
	sceneList34Clearing
	sceneList24Base
	sceneList34Base
)

type sceneManagerListCloseCall struct {
	head     any
	stopped  error
	returned bool
}

func (l *sceneManagerList) initialize(kind sceneManagerListKind) {

	l.count = 0
	l.head = nil
	l.tail = nil
	l.kind = kind
	if kind == sceneManagerList24 {
		l.dispatch = sceneList24Constructed
	} else {
		l.dispatch = sceneList34Constructed
	}
	l.constructed = true
}

func (l *sceneManagerList) destroy() error {
	if l == nil || !l.constructed {
		return errors.New("scene manager list has no constructed embedded owner")
	}
	if l.closeCall == nil {
		if l.kind == sceneManagerList24 {
			l.dispatch = sceneList24Clearing
		} else {
			l.dispatch = sceneList34Clearing
		}
		l.closeCall = &sceneManagerListCloseCall{head: l.head}
	}
	c := l.closeCall
	if c.returned {
		return nil
	}
	if c.stopped != nil {
		return c.stopped
	}
	if c.head != nil {
		c.stopped = errors.New("scene manager list reached an unbound physical pooled cell NEXT/v8")
		return c.stopped
	}

	l.count = 0
	l.head = nil
	l.tail = nil
	if l.kind == sceneManagerList24 {
		l.dispatch = sceneList24Base
	} else {
		l.dispatch = sceneList34Base
	}
	c.returned = true
	return nil
}
