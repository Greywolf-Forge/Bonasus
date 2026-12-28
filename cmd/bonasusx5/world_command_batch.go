//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import "bonasusx5/internal/presentation"

type worldCommandDispatch struct {
	before  func(int) (bool, error)
	input   func(worldCommand) (bool, error)
	receive func(func() error) (bool, error)
	frame   func(*presentation.UnitFrame) (bool, error)
}

func (b *worldLink) cancelWorldCommands(events []worldCommand) {
	for _, event := range events {
		if event.input != nil && event.input.wheelReply != nil {
			event.input.wheelReply <- false
		}
		if event.input == nil && event.control == nil && event.motion == nil && event.navigation == nil && event.unitFrame == nil {
			b.framePending.Store(false)
		}
	}
}

func (b *worldLink) applyWorldCommandBatch(d worldCommandDispatch) error {
	events := b.commands.Take()
	cursor := 0
	defer func() { b.cancelWorldCommands(events[cursor:]) }()
	for {
		stopped := false
		proceed, err := d.receive(func() error {
			for cursor < len(events) && events[cursor].unitFrame == nil {
				allowed, err := d.before(cursor)
				if err != nil || !allowed {
					stopped = true
					return err
				}
				event := events[cursor]
				cursor++
				allowed, err = d.input(event)
				if err != nil || !allowed {
					stopped = true
					return err
				}
			}
			if cursor < len(events) {

				allowed, err := d.before(cursor)
				if err != nil || !allowed {
					stopped = true
					return err
				}
			}
			return nil
		})
		if err != nil || !proceed || stopped {
			return err
		}
		if cursor == len(events) {
			return nil
		}
		frame := events[cursor].unitFrame
		cursor++
		proceed, err = d.frame(frame)
		if err != nil || !proceed {
			return err
		}
		if cursor == len(events) {
			return nil
		}
	}
}
