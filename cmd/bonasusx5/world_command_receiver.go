//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"time"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
)

type worldCommandReceiver struct {
	state                   session.TurnSlice
	firstFrameApplied       bool
	firstEngineFrameApplied bool
	applicationDone         func() (bool, error)
	acceptLoadingRelease    func() error
	handlePlotCallback      func(plotCallbackRequest)
	apply                   func() error
}

func (r *worldCommandReceiver) enterFirstLoadingFrame(b *worldLink, pending bool) error {
	if r.firstFrameApplied || pending {
		return errors.New("duplicate or unexpected first Loading frame")
	}
	if !b.loadingFirstUpdate && r.acceptLoadingRelease != nil {
		if err := r.acceptLoadingRelease(); err != nil {
			return err
		}
	}
	if !b.loadingFirstUpdate {
		return errors.New("duplicate or unexpected first Loading frame")
	}
	return nil
}

func (b *worldLink) installWorldCommandReceiver(p gamecore.Provider, saves *singlePlayerSaves, state session.TurnSlice) (*worldCommandReceiver, error) {
	if b.commandReceiver != nil || b.unitFrameReceiverLive.Load() {
		return nil, errors.New("WORLD command receiver is already installed")
	}
	if err := b.requirePlotConstruction(true); err != nil {
		return nil, err
	}
	if b.latest.Load() == nil {
		return nil, errors.New("WORLD command receiver requires a complete capture")
	}
	receiver := b.newWorldCommandReceiver(p, saves, state)
	b.commandReceiver = receiver
	b.unitFrameReceiverLive.Store(true)
	return receiver, nil
}

func (b *worldLink) newWorldCommandReceiver(p gamecore.Provider, saves *singlePlayerSaves, state session.TurnSlice) *worldCommandReceiver {
	receiver := &worldCommandReceiver{state: state}
	var err error

	receiver.applicationDone = func() (bool, error) {
		done, err := session.ApplicationDone(p)
		if err == nil && done {
			b.exitDesktop = true
			b.clean.Store(true)
		}
		return done, err
	}
	receivePlotCallback := b.plotCallbackReceivers(p)
	receiver.handlePlotCallback = func(request plotCallbackRequest) {
		start := b.profiler.simStart()
		request.answer(receivePlotCallback)
		name := "sdk_plot_sound"
		if request.kind == plotCallbackEffect {
			name = "sdk_plot_effect"
		}
		b.profiler.simEnd(name, start, receiver.state.Turn, receiver.state.LocalTurn)
	}
	var inputs worldInputs
	type pendingMoveProfile struct {
		receipt *profilePointerMove
		result  *session.MoveResult
	}
	var moveProfiles []pendingMoveProfile
	var changed bool
	var firstFrameInBatch bool
	beforeCommand := func(index int) (bool, error) {
		if done, err := receiver.applicationDone(); err != nil || done {
			return !done, err
		}
		if index != 0 {
			b.servicePendingPlotCallback(receiver.handlePlotCallback)
		}
		done, err := receiver.applicationDone()
		return !done, err
	}
	dispatch := func(event worldCommand) (bool, error) {

		if event.input != nil {
			changed = true
		}
		if event.control != nil {
			b.profiler.input("gfc", event.posted)

			if pointer := event.control.PrivateScene; pointer != nil && !pointer.CandidateActivation {
				_, err := saves.rt.Dispatch(*event.control)
				if err != nil && !onlyErrorCause(err, gfc.ErrRetiredScreenInput) {
					return false, fmt.Errorf("dispatch model input: %w", err)
				}
				return true, nil
			}
			changed = true
			if e := b.overlay.dispatch(saves.rt, p, *event.control); e != nil {
				return false, e
			}
			if done, err := receiver.applicationDone(); err != nil || done {
				return !done, err
			}
			if e := b.publishMapAppearance(p); e != nil {
				return false, e
			}
			return true, nil
		}
		if event.motion != nil {
			b.profiler.input("motion", event.posted)
			capture, err := session.HandleInterfacePointerMotion(p, *event.motion, b)
			changed = changed || capture
			if err != nil {
				return false, err
			}
			return true, nil
		}
		if event.navigation != nil {
			navigation := event.navigation
			if !navigation.Allowed || !navigation.Focused || b.files.prompt.Load() != nil || b.overlay.blocksWorld() {
				return true, nil
			}
			player, team, err := session.ActivePerspective(p)
			if err != nil {
				return false, err
			}
			if player != navigation.Player || team != navigation.Team {
				return true, nil
			}
			if _, err := session.ObserveMainCameraNavigation(p, navigation.Input, &navigation.scroll); err != nil {
				return false, fmt.Errorf("physical Main navigation: %w", err)
			}

			return true, nil
		}
		if event.input == nil {
			if event.firstFrame {
				if err := receiver.enterFirstLoadingFrame(b, firstFrameInBatch); err != nil {
					return false, err
				}
				firstFrameInBatch = true
			}
			update, e := session.ReportFrameUpdate(p, event.frameDelta)
			if e != nil {
				return false, e
			}
			if update.Called && b.overlay != nil {
				if e := b.overlay.pump(p); e != nil {
					return false, e
				}
			}
			b.framePending.Store(false)
			if update.Called || update.VisualChange {
				receiver.state, e = session.ReadTurnSlice(p)
				if e != nil {
					return false, e
				}
				changed = true
			}
			return true, nil
		}
		cmd := *event.input
		inputSample := b.profiler.input("ground", cmd.posted)
		if inputSample != nil && cmd.Key != nil {
			inputSample.Key, inputSample.Down = cmd.Key.Token, cmd.Key.Down
		}
		if inputSample != nil && cmd.Pointer != nil {
			inputSample.Pointer = &profilePointer{Button: cmd.Pointer.Button, ClientX: cmd.Pointer.ClientX,
				ClientY: cmd.Pointer.ClientY, Down: cmd.Pointer.Down}
		}

		if b.overlay.blocksInput(cmd.Key != nil) || b.files.prompt.Load() != nil {
			if cmd.wheelReply != nil {
				cmd.wheelReply <- false
			}
			if err := session.ReleaseGroundInput(p); err != nil {
				return false, err
			}
			return true, nil
		}

		player, team, e := session.ActivePerspective(p)
		if e != nil {
			return false, e
		}
		action := &issuedMove{Target: cmd}
		if player != cmd.Player || team != cmd.Team {
			if err := session.ReleaseGroundInput(p); err != nil {
				return false, err
			}
			action.Rejected = "map perspective changed"
		} else if cmd.Flyout != nil {
			menu, e := session.CurrentFlyout(p)
			if e != nil {
				return false, e
			}
			accepted, e := session.ReplyFlyout(p, *cmd.Flyout)
			if e != nil {
				return false, e
			}
			if accepted {
				action.Flyout = &flyoutChoice{Serial: menu.Serial, Ordinal: cmd.Flyout.Ordinal, Text: menu.Rows[cmd.Flyout.Ordinal].Text}
			}
			if !accepted && !cmd.Flyout.Dismiss {
				action.Rejected = "flyout was closed"
			}
		} else if cmd.Key != nil {
			var result *session.KeyAction
			var err error
			if b.overlay != nil && b.overlay.contact.dialog != 0 && cmd.Key.Down {
				result, err = b.overlay.contactKey(p, saves.rt, *cmd.Key)
			} else {
				result, err = session.HandleInterfaceKey(p, *cmd.Key, func(code int) (bool, error) {
					return saves.rt.DispatchScreenKey(code, *cmd.Key)
				})
			}
			if err != nil {
				return false, fmt.Errorf("world key %s: %w", cmd.Key.Token, err)
			}
			if result.CloseScreenGroup && b.overlay != nil {
				if e := saves.rt.CloseScreenGroup(-1); e != nil {
					return false, e
				}
			}
			if result.OpenMenu {
				if e := b.overlay.openMenu(p); e != nil {
					return false, e
				}
			}
			action.KeyAction = result
			if result != nil {
				action.Rejected = result.Unavailable
			}
		} else if cmd.Pointer != nil {
			var ids []int32
			if b.overlay != nil {
				ids = b.overlay.controls.Snapshot().InputScreenIDs()
			}
			result, err := session.HandleGroundPointer(p, *cmd.Pointer, ids, receiver.state.LocalTurn)
			if err != nil {
				return false, fmt.Errorf("ground button %d at (%d,%d): %w", cmd.Pointer.Button, cmd.Pointer.ClientX, cmd.Pointer.ClientY, err)
			}
			action.Pointer = &result
			action.Target.X, action.Target.Y = result.X, result.Y
			action.Rejected = result.Unavailable
			if result.Move != nil {
				action.Result = result.Move
				if inputSample != nil && inputSample.Pointer != nil {

					receipt := new(profilePointerMove)
					inputSample.Pointer.Move = receipt
					moveProfiles = append(moveProfiles, pendingMoveProfile{receipt, result.Move})
				}
			}
		}
		if cmd.wheelReply != nil {
			cmd.wheelReply <- (action.Pointer != nil && action.Pointer.CameraWheel)
		}
		if b.overlay != nil {
			if err := b.overlay.pump(p); err != nil {
				return false, err
			}
		}
		receiver.state, err = session.ReadTurnSlice(p)
		if err != nil {
			return false, err
		}
		inputs.record(action)
		changed = true
		return true, nil
	}
	receive := func(run func() error) (bool, error) {
		firstFrameInBatch = false
		received, err := session.WithWorldInputBatch(p, run)

		for _, move := range moveProfiles {
			*move.receipt = profilePointerMove{Unit: move.result.Unit, Before: move.result.Before,
				After: move.result.After, Messages: move.result.Messages, AtNS: time.Since(b.profiler.start).Nanoseconds()}
		}
		clear(moveProfiles)
		moveProfiles = moveProfiles[:0]
		if err != nil {
			return false, err
		}
		if done, err := receiver.applicationDone(); err != nil || done {
			return !done, err
		}
		receiver.state, err = session.ReadTurnSlice(p)
		if err != nil {
			return false, err
		}
		camera, err := session.CurrentCamera(p)
		if err != nil {
			return false, err
		}
		incarnation, err := session.UnitFrameIncarnation(p)
		if err != nil {
			return false, err
		}
		if changed || received != 0 || b.latest.Load().needsFrameCapture(receiver.state, camera, incarnation, b.unitPresentation.Mark()) {
			if err := b.capture(p, receiver.state, &inputs); err != nil {
				return false, fmt.Errorf("publish after input: %w", err)
			}
		}
		changed = false

		receiver.firstFrameApplied = receiver.firstFrameApplied || firstFrameInBatch
		return true, nil
	}
	advanceFrame := func(frame *presentation.UnitFrame) (proceed bool, err error) {
		err = b.withRendererRetirementDrawing(func() error {
			if b.unitFrameRunning || b.unitFrameBegin != nil {
				return errors.New("Engine frame already owns the SDK continuation")
			}
			b.unitFrameRunning = true
			defer func() { b.unitFrameRunning, b.unitFrameBegin = false, nil }()
			if err := b.beginUnitFrame(p, *frame); err != nil {
				return err
			}
			var value *presentation.UnitFramePublication
			var publicationMark uint64
			var e error

			proceed, e = receive(func() error {

				defer func() {
					b.unitFrameBegin.globalsBorrowed = false
					b.unitFrameBegin.cpu.Release()
					b.unitFrameBegin.cpu = nil
				}()
				frameStart := b.profiler.simStart()
				var cpuStart int64
				var cpuErr error
				if !frameStart.IsZero() {
					b.unitTiming = &unitFrameTiming{Ordinal: frame.Ordinal, ThreadCPUNS: -1}
					cpuStart, cpuErr = platform.ThreadCPU()
				}
				var e error
				value, e = session.AdvanceUnitFrameWithMainCamera(p, *frame, func(current presentation.UnitFrame) error {
					return b.bindCurrentPlotCamera(p, current)
				})
				if e == nil {
					e = b.publishFrameFog(value)
				}
				if e == nil {
					e = b.ambience.Load().Advance(p, value.Frame.Delta)
				}
				if e == nil {
					publicationMark = b.unitPresentation.Mark()
				}
				sample := b.profiler.simEnd("unit_frame", frameStart, receiver.state.Turn, receiver.state.LocalTurn)
				if timing := b.unitTiming; timing != nil {
					b.unitTiming = nil
					if sample != nil {
						if cpuEnd, err := platform.ThreadCPU(); err == nil && cpuErr == nil && cpuEnd >= cpuStart {
							timing.ThreadCPUNS = cpuEnd - cpuStart
						}
						sample.UnitTiming = timing
					}
				}
				b.profiler.recordUnitPublication(sample, value)
				return e
			})
			if e != nil || !proceed {
				return e
			}
			if e := b.publishUnitFrame(value, publicationMark); e != nil {
				return e
			}
			receiver.firstEngineFrameApplied = receiver.firstEngineFrameApplied || b.loadingFirstUpdate
			return nil
		})
		if err != nil {
			err = errors.Join(err, b.diagnostics.frameFailure(*frame, b.latest.Load(), err))
		}
		return proceed, err
	}
	receiver.apply = func() error {
		return b.withRendererRetirementBatch(func() error {
			inputs, changed = b.latest.Load().worldInputs, false
			return b.applyWorldCommandBatch(worldCommandDispatch{
				before: beforeCommand, input: dispatch, receive: receive, frame: advanceFrame,
			})
		})
	}
	return receiver
}
