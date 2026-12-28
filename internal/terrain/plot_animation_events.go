// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func receivePlotAnimationEventWithReceivers(tree *nap.CurrentTree, actor *nap.CurrentActor, event nap.CurrentAnimationEvent, host *PlotHostState, snapshot bool, receivers PlotAnimationReceivers) error {
	if actor == nil || host == nil || !host.TextReceiverReady {
		return errors.New("Plot animation callback lacks its actual process receiver")
	}
	if event.Kind != nap.CurrentTextEvent {
		return nil
	}

	var err error
	if snapshot {
		_, _, err = actor.BorrowKFM().CurrentKFResourceSnapshot(event.Sequence)
	} else {
		_, _, err = actor.BorrowKFM().CurrentKFResource(event.Sequence)
	}
	if err != nil {
		return err
	}
	return presentation.DispatchAnimationText(event, presentation.AnimationTextServices{
		Disabled: func() (bool, error) { return host.TextCallbacksDisabled, nil },
		Command: func(command presentation.UnitTextCommand) error {
			if command.Kind == presentation.UnitTextEffect {
				if receivers.Effect == nil {
					return fmt.Errorf("Plot animation TextKey %q requires its actual EFFECT receiver", command.Source)
				}
				view, err := tree.ActorView(actor)
				if err != nil {
					return err
				}
				return receivers.Effect(view, event, command.Payload)
			}
			if command.Kind != presentation.UnitTextSound {
				return fmt.Errorf("Plot animation TextKey %q has an unknown command", command.Source)
			}
			source, admitted, err := actor.ObserveSoundSource(event)
			if err != nil || !admitted {
				return err
			}
			if receivers.Sound == nil {
				return errors.New("Plot SOUND lacks its actual host receiver")
			}
			return dispatchPlotSoundTokens(command.Payload, func(name string) error {
				if err := source.ValidateFrame(actor, event); err != nil {
					return err
				}
				if err := receivers.Sound(source, event, name); err != nil {
					return err
				}
				return source.ValidateFrame(actor, event)
			})
		},
	})
}
