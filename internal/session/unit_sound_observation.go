//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"strings"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/presentation"
)

const unitSoundRecordLimit = 4096
const unitSoundTextByteLimit = 4 << 20

type unitSoundTokenReport struct {
	Index                                     int
	Name                                      string
	NoVoice                                   string `json:"NoVoice,omitempty"`
	DispatchReached                           bool
	VoiceHandle                               int32
	SameOutput                                bool
	DispatchError, ReturnedError              string
	CleanupEntered, DebtAdded, FinishObserved bool
	RetirementAfterFinish, Retirement         string
}
type unitSoundCommandReport struct {
	IdentityKnown      bool
	Incarnation        uint32
	Serial, Generation uint64
	Member             int
	Unit               UnitRef
	Command            presentation.UnitTextCommand
	TokensSeen         int
	Tokens             []unitSoundTokenReport
	Error              string
}
type unitSoundReport struct {
	Schema                                                   string
	OutputAttached, CloseAttempted                           bool
	CloseError, SessionError                                 string
	CaptureComplete                                          bool
	RecordLimit, TextByteLimit                               int
	CommandsSeen, TokensSeen, CommandsDropped, TokensDropped int
	PhysicalStarts, TokenErrors                              int
	NoVoiceByReason                                          map[string]int
	Commands                                                 []unitSoundCommandReport
}
type unitSoundObservedToken struct {
	report  unitSoundTokenReport
	retired <-chan struct{}
}
type unitSoundObservedCommand struct {
	report unitSoundCommandReport
	tokens []*unitSoundObservedToken
}

type unitSoundObservation struct {
	commands                                     []*unitSoundObservedCommand
	commandsSeen, tokensSeen, records, textBytes int
	physicalStarts, tokenErrors                  int
	noVoiceByReason                              map[string]int
	incomplete                                   bool
	outputAttached, closeAttempted               bool
	closeError                                   string
}
type unitSoundTokenTrace struct {
	observation *unitSoundObservation
	token       *unitSoundObservedToken
}

func (o *unitSoundObservation) reserve(textBytes int) bool {
	if o.records >= unitSoundRecordLimit || textBytes > unitSoundTextByteLimit-o.textBytes {
		o.incomplete = true
		return false
	}
	o.records++
	o.textBytes += textBytes
	return true
}
func (o *unitSoundObservation) text(value string) string {
	if value == "" {
		return ""
	}
	if len(value) > unitSoundTextByteLimit-o.textBytes {
		o.incomplete = true
		return "[omitted: observation text budget]"
	}
	o.textBytes += len(value)
	return strings.Clone(value)
}
func (o *unitSoundObservation) begin(sub *unitSubRuntime, call unitSubCall, command presentation.UnitTextCommand) *unitSoundObservedCommand {
	if o == nil {
		return nil
	}
	report := unitSoundCommandReport{Command: command}
	if sub != nil && sub.owner != nil && call.queries.body != nil {
		report.IdentityKnown = true
		report.Incarnation, report.Serial, report.Generation = sub.owner.incarnation, sub.owner.serial, sub.owner.generation
		report.Member, report.Unit = sub.ordinal, call.queries.body.Unit
	} else {
		o.incomplete = true
	}
	return o.beginCopied(report)
}
func (o *unitSoundObservation) beginCopied(report unitSoundCommandReport) *unitSoundObservedCommand {
	o.commandsSeen++
	command := &report.Command
	size := len(command.Source) + len(command.Payload) + len(command.Event.Text)
	if !o.reserve(size) {
		return nil
	}
	command.Source, command.Payload = strings.Clone(command.Source), strings.Clone(command.Payload)
	command.Event.Text = strings.Clone(command.Event.Text)
	value := &unitSoundObservedCommand{report: report}
	o.commands = append(o.commands, value)
	return value
}
func (o *unitSoundObservation) token(command *unitSoundObservedCommand, name string) unitSoundTokenTrace {
	if o == nil {
		return unitSoundTokenTrace{}
	}
	o.tokensSeen++
	if command == nil {
		return unitSoundTokenTrace{observation: o}
	}
	index := command.report.TokensSeen
	command.report.TokensSeen++
	if !o.reserve(len(name)) {
		return unitSoundTokenTrace{observation: o}
	}
	token := &unitSoundObservedToken{report: unitSoundTokenReport{Index: index, Name: strings.Clone(name)}}
	command.tokens = append(command.tokens, token)
	return unitSoundTokenTrace{observation: o, token: token}
}
func (o *unitSoundObservation) end(command *unitSoundObservedCommand, err error) {
	if o == nil || command == nil {
		return
	}
	if err != nil {
		command.report.Error = o.text(err.Error())
	}
}

func unitSoundRetirement(handle int32, retired <-chan struct{}) string {
	if handle <= 0 {
		return "unconfirmed"
	}
	if retired == nil {
		return "unobserved"
	}
	select {
	case <-retired:
		return "retired"
	default:
		return "pending"
	}
}

func (trace unitSoundTokenTrace) noVoice(reason string) {
	o := trace.observation
	if o == nil {
		return
	}
	if o.noVoiceByReason == nil {
		o.noVoiceByReason = make(map[string]int)
	}
	o.noVoiceByReason[reason]++
	if trace.token != nil {
		trace.token.report.NoVoice = reason
	}
}

func (trace unitSoundTokenTrace) dispatch(voice unitAudioLease, expected *audio.Output, err error) {
	if voice.handle > 0 && trace.observation != nil {
		trace.observation.physicalStarts++
	}
	if trace.token == nil {
		return
	}
	r := &trace.token.report
	r.DispatchReached, r.VoiceHandle = true, voice.handle
	r.SameOutput = voice.handle > 0 && voice.output != nil && voice.output == expected
	r.CleanupEntered = err != nil && voice.handle > 0
	if err != nil {
		r.DispatchError = trace.observation.text(err.Error())
	}
	if voice.handle > 0 {
		trace.token.retired = voice.retired
	}
}
func (trace unitSoundTokenTrace) finish(err error, debtAdded bool) {
	if err != nil && trace.observation != nil {
		trace.observation.tokenErrors++
	}
	if trace.token == nil {
		return
	}
	r := &trace.token.report
	r.FinishObserved, r.DebtAdded = true, debtAdded
	if err != nil {
		r.ReturnedError = trace.observation.text(err.Error())
	}
	r.RetirementAfterFinish = unitSoundRetirement(r.VoiceHandle, trace.token.retired)
}

func (sub *unitSubRuntime) finishObservedSoundDispatch(voice unitAudioLease, dispatchErr error, expected *audio.Output, trace unitSoundTokenTrace) (unitAudioLease, error) {
	if trace.observation == nil {
		return sub.finishSoundDispatch(voice, dispatchErr)
	}
	trace.dispatch(voice, expected, dispatchErr)
	debt := len(sub.audioDebt)
	result, err := sub.finishSoundDispatch(voice, dispatchErr)
	trace.finish(err, len(sub.audioDebt) > debt)
	return result, err
}

func (o *unitSoundObservation) report(sessionErr error) unitSoundReport {
	r := unitSoundReport{Schema: "x5.unit-sound-observation.v1", OutputAttached: o.outputAttached,
		CloseAttempted: o.closeAttempted, CloseError: o.closeError,
		RecordLimit: unitSoundRecordLimit, TextByteLimit: unitSoundTextByteLimit,
		PhysicalStarts: o.physicalStarts, TokenErrors: o.tokenErrors, NoVoiceByReason: maps.Clone(o.noVoiceByReason),
		CommandsSeen: o.commandsSeen, TokensSeen: o.tokensSeen}
	if sessionErr != nil {
		r.SessionError = o.text(sessionErr.Error())
	}
	retainedTokens := 0
	for _, command := range o.commands {
		value := command.report
		value.Tokens = nil
		for _, token := range command.tokens {
			item := token.report
			item.Retirement = unitSoundRetirement(item.VoiceHandle, token.retired)
			if !item.FinishObserved {
				o.incomplete = true
			}
			value.Tokens = append(value.Tokens, item)
			retainedTokens++
		}
		r.Commands = append(r.Commands, value)
	}
	r.CommandsDropped, r.TokensDropped = o.commandsSeen-len(o.commands), o.tokensSeen-retainedTokens
	r.CaptureComplete = !o.incomplete && r.CommandsDropped == 0 && r.TokensDropped == 0
	return r
}
func (o *unitSoundObservation) writeReport(out io.Writer, sessionErr error) error {
	data, err := json.Marshal(o.report(sessionErr))
	if err != nil {
		return fmt.Errorf("Unit SOUND observation JSON: %w", err)
	}
	data = append(data, '\n')
	n, err := out.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return fmt.Errorf("Unit SOUND observation output: %w", err)
	}
	return nil
}
