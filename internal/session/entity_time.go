// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

type entityTimeList[T comparable] struct {
	root  entityTimeNode[T]
	count int
}
type entityTimeNode[T comparable] struct {
	next, previous *entityTimeNode[T]
	owner          *entityTimeList[T]
	model          T
}

func (l *entityTimeList[T]) initialize() {
	if l.root.next == nil {
		l.root.next, l.root.previous = &l.root, &l.root
		l.root.owner = l
	}
}
func (l *entityTimeList[T]) append(model T) {
	l.initialize()
	n := &entityTimeNode[T]{next: &l.root, previous: l.root.previous, owner: l, model: model}
	l.root.previous.next, l.root.previous = n, n
	l.count++
}
func (l *entityTimeList[T]) removeFirst(model T) bool {
	if l.root.next == nil {
		return false
	}
	for n := l.root.next; n != &l.root; n = n.next {
		if n.model != model {
			continue
		}
		n.previous.next, n.next.previous = n.next, n.previous
		n.owner = nil
		var zero T
		n.model = zero
		l.count--
		return true
	}
	return false
}

func (l *entityTimeList[T]) walk(call func(T) error) error {
	if l.root.next == nil {
		return nil
	}
	var zero T
	for n := l.root.next; n != &l.root; {
		if n.model != zero {
			if call == nil {
				return errors.New("time callback is missing")
			}
			if err := call(n.model); err != nil {
				return err
			}
		}
		if n.owner != l {
			return &nap.UnsupportedCurrent{Operation: "time callback removed its own node"}
		}
		n = n.next
	}
	return nil
}
func (l *entityTimeList[T]) clear() {
	if l.root.next == nil {
		return
	}
	var zero T
	for n := l.root.next; n != &l.root; {
		next := n.next
		n.owner, n.next, n.previous, n.model = nil, nil, nil, zero
		n = next
	}
	l.root.next, l.root.previous, l.count = &l.root, &l.root, 0
}
