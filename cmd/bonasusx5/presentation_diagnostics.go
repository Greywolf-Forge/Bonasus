//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/presentationdiag"
	"bonasusx5/internal/window"
)

type playDiagnostics struct {
	journal         *presentationdiag.Journal
	file            *os.File
	directory, path string
	log             io.Writer
	worldTerminals  []string
}

func openPlayDiagnostics(directory string, policy window.FailurePolicy, log io.Writer) (*playDiagnostics, error) {
	if directory == "" {
		return nil, nil
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(directory)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("presentation diagnostics require an existing directory")
	}
	file, err := os.CreateTemp(directory, "presentation-*.jsonl")
	if err != nil {
		return nil, err
	}
	journal, err := presentationdiag.NewJournal(file, policy, presentationdiag.DefaultMaxGroups)
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	d := &playDiagnostics{journal: journal, file: file, directory: directory, path: file.Name(), log: log}
	if err = json.NewEncoder(log).Encode(struct {
		Type, Journal, Policy string
	}{"PresentationDiagnosticsOpened", d.path, policy.String()}); err != nil {
		return nil, d.finish(err)
	}
	return d, nil
}

func (d *playDiagnostics) borrowedJournal() *presentationdiag.Journal {
	if d == nil {
		return nil
	}
	return d.journal
}

func (d *playDiagnostics) locator() string {
	if d == nil {
		return ""
	}
	return d.path
}

func (d *playDiagnostics) borrow(directory string, policy window.FailurePolicy) error {
	if d == nil {
		return nil
	}
	if policy != d.journal.Policy() {
		return errors.New("WORLD cannot change the active diagnostic policy")
	}
	if directory != "" {
		absolute, err := filepath.Abs(directory)
		if err != nil {
			return err
		}
		if absolute != d.directory {
			return errors.New("WORLD cannot replace its outer diagnostic journal")
		}
	}
	return nil
}

func diagnosticTerminal(err error) error {
	var profile *menuProfileChange
	if errors.As(err, &profile) && onlyErrorCause(err, profile) {
		return nil
	}
	var world *worldTransition
	if errors.As(err, &world) && onlyErrorCause(err, world) {
		return nil
	}
	return err
}

func (d *playDiagnostics) finish(cause error) error {
	if d == nil {
		return cause
	}
	terminal := diagnosticTerminal(cause)
	var observeErr error
	if terminal != nil {
		observeErr = d.journal.Observe(presentationdiag.Event{
			Family: "application_terminal", Operation: "STOP",
			Callsite: "main.runWorldIn", Owner: presentationdiag.Owner{Kind: "application", Member: -1},
			Prefix:    "runtime return after attempted cleanup; the complete error chain is preserved",
			Isolation: "no local continuation authority", Action: presentationdiag.Stopped, Cause: terminal.Error(),
		})
	}
	summary, finishErr := d.journal.Finish(terminal)
	closeErr := d.file.Close()
	if observeErr != nil || finishErr != nil || closeErr != nil {
		summary.Status = "UNKNOWN"
	}
	logErr := json.NewEncoder(d.log).Encode(struct {
		Type, Journal, Policy, Status string
		Occurrences                   uint64
		Groups                        int
		UntrackedOccurrences          uint64
		JournalClosed                 bool
		WorldTerminals                []string
	}{
		"PresentationDiagnosticsClosed", d.path, summary.Policy, summary.Status,
		summary.Total, len(summary.Groups), summary.UntrackedOccurrences, closeErr == nil,
		append([]string(nil), d.worldTerminals...),
	})
	return errors.Join(cause, observeErr, finishErr, closeErr, logErr)
}

func (d *playDiagnostics) observeLimitation(e presentationdiag.Event) {
	if d != nil {
		_ = d.journal.Observe(e)
	}
}

func diagnosticMoment(frame presentation.UnitFrame, world *worldObservation) presentationdiag.Moment {
	moment := presentationdiag.Moment{FrameKnown: frame.Ordinal != 0, Frame: frame.Ordinal}
	if world != nil && frame.Incarnation != 0 && world.unitIncarnation == frame.Incarnation {
		moment.TurnKnown, moment.Turn, moment.TurnRevision = true, int64(world.turn), world.revision
	}
	return moment
}

func (d *playDiagnostics) frameFailure(frame presentation.UnitFrame, world *worldObservation, cause error) error {
	if d == nil || cause == nil {
		return nil
	}
	return d.journal.Observe(presentationdiag.Event{
		Family: "sdk_presentation_frame", Operation: "FRAME",
		Callsite:  "worldLink.runGame.advanceFrame",
		Owner:     presentationdiag.Owner{Kind: "WorldFrame", Incarnation: frame.Incarnation, Member: -1},
		At:        diagnosticMoment(frame, world),
		Prefix:    "reached Engine frame prefix retained; no publication or ACK synthesized",
		Isolation: "shared SDK frame failure requires controlled stop",
		Action:    presentationdiag.Stopped, Cause: cause.Error(),
	})
}

func (d *playDiagnostics) draw(attempt *window.UnitDrawAttempt, frame presentation.UnitFrame, world *worldObservation, cause error) error {
	if d == nil {
		return nil
	}
	at := diagnosticMoment(frame, world)
	if attempt != nil {
		if attempt.Incarnation != frame.Incarnation || attempt.Ordinal != frame.Ordinal {
			return errors.New("diagnostic DRAW attempt differs from the reached publication")
		}
		for _, sample := range attempt.TextureErrors {
			if err := d.journal.Observe(presentationdiag.Event{
				Family: "unit_base_texture", Operation: "DRAW", Source: sample.Source,
				Controller: "Unit BASE", Callsite: "currentUnitDrawPass.recordUnitBase",
				ObjectKnown: true, Object: sample.Object,
				Owner: presentationdiag.Owner{Kind: "UnitSub", Incarnation: attempt.Incarnation, Serial: sample.Draw.Serial, Generation: sample.Draw.Generation, Member: sample.Draw.Member},
				At:    at, Action: presentationdiag.ObservedLimitation, Disposition: presentationdiag.ErrorTextureBound,
				Prefix: "Unit BASE bound the renderer error image", Cause: fmt.Sprintf("source texture %q", sample.Filename),
			}); err != nil {
				return err
			}
		}
		for _, refusal := range attempt.Refusals {
			action := presentationdiag.Stopped
			isolation := "STRICT receiver suffix stopped; application terminal is reported separately"
			if d.journal.Policy() == presentationdiag.Degrade {
				action = presentationdiag.Isolated
				isolation = "figure quarantined for the reached DRAW; validated RAW suffix only; no Complete or parity claim"
			}
			if err := d.journal.Observe(presentationdiag.Event{
				Family: "raw_material_admission", Operation: "DRAW", Source: refusal.Source,
				Controller: "CURRENT RAW material receiver", Callsite: "GeometryResidency.selectUnitRawProgram",
				ObjectKnown: true, Object: refusal.Object,
				Owner: presentationdiag.Owner{Kind: "UnitSub", Incarnation: attempt.Incarnation,
					Serial: refusal.Draw.Serial, Generation: refusal.Draw.Generation, Member: refusal.Draw.Member},
				At:        at,
				Prefix:    fmt.Sprintf("retained material refusal after shared RS28; fog_changed=%t; prior leases retained; no new lease", refusal.FogStateChanged),
				Isolation: isolation, Action: action, Cause: refusal.Reason,
			}); err != nil {
				return err
			}
		}
		if cause == nil && (attempt.Stopped || attempt.PartialMessages != 0) && len(attempt.Refusals) == 0 {
			reason := attempt.FailureReason
			if reason == "" {
				reason = attempt.FirstPartial
			}
			event := presentationdiag.Event{
				Family: "incomplete_draw", Operation: "DRAW", Callsite: "Land.ApplyCurrentUnitFrame",
				Owner: presentationdiag.Owner{Kind: "Draw", Incarnation: attempt.Incarnation,
					Serial: attempt.FailureSource.Serial, Generation: attempt.FailureSource.Generation, Member: attempt.FailureSource.Member},
				At: at, Prefix: "existing reached DRAW prefix; incomplete suffix",
				Isolation: "observation only; no new continuation authority", Action: presentationdiag.Stopped, Cause: reason,
			}

			src := attempt.FailureSource
			if attempt.Stopped && src.Present {
				if src.OrdinaryEffect {
					event.Source = src.EffectSource
				} else {
					event.Source = attempt.FailureViewSource
				}
				if f := attempt.ProgramFailure; f != nil && f.Draw == src {
					event.Source, event.ObjectKnown, event.Object = f.Source, true, f.Object
					event.Prefix += fmt.Sprintf("; shape=%q shader=%q implementation=%d", f.Name, f.Shader, f.ShaderImplementation)
				}
			}
			return d.journal.Observe(event)
		}
	}
	if cause != nil {
		return d.journal.Observe(presentationdiag.Event{
			Family: "renderer_frame", Operation: "DRAW", Callsite: "Land.ApplyCurrentUnitFrame",
			Owner: presentationdiag.Owner{Kind: "Draw", Incarnation: frame.Incarnation, Member: -1},
			At:    at, Prefix: "actual DRAW return including attempted finalization",
			Isolation: "renderer or cleanup failure requires controlled stop", Action: presentationdiag.Stopped, Cause: cause.Error(),
		})
	}
	return nil
}
