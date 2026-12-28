// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type currentKFMTextFrame struct {
	tool           *currentKFMTool
	metadata       *KFMManager
	data           []byte
	offset         int
	line           [256]byte
	tokenAt        int
	phase          string
	currentID      uint32
	currentIDKnown bool
	action         *currentKFMAction
	transition     *currentKFMTransition
	defaultToken   string
	kfScratch      [260]byte
	finalized      bool
}

type currentKFMTextFormatError struct{ phase string }

func (e *currentKFMTextFormatError) Error() string {
	return fmt.Sprintf("KFM text format code 0x0e at %s", e.phase)
}
func (f *currentKFMTextFrame) format() error {
	return &currentKFMTextFormatError{phase: f.phase}
}
func (f *currentKFMTextFrame) stop(why string) error {
	return unsupportedCurrent("physical KFM text at %s: %s", f.phase, why)
}

func (f *currentKFMTextFrame) nextLine() bool {
	start, n := f.offset, 0
	for f.offset < len(f.data) && n < 255 {
		c := f.data[f.offset]
		f.offset++
		if c == '\n' {
			break
		}
		if c != '\r' {
			f.line[n] = c
			n++
		}
	}
	f.line[n], f.tokenAt = 0, 0
	return f.offset != start
}

func (f *currentKFMTextFrame) token(delimiters string) (string, bool) {
	at := f.tokenAt
	for at < len(f.line) && f.line[at] != 0 && strings.IndexByte(delimiters, f.line[at]) >= 0 {
		at++
	}
	if at >= len(f.line) || f.line[at] == 0 {
		f.tokenAt = at
		return "", false
	}
	start := at
	for at < len(f.line) && f.line[at] != 0 && strings.IndexByte(delimiters, f.line[at]) < 0 {
		at++
	}
	value := string(f.line[start:at])
	f.tokenAt = at
	if at < len(f.line) && f.line[at] != 0 {
		f.line[at] = 0
		f.tokenAt++
	}
	return value, true
}
func (f *currentKFMTextFrame) required() (string, error) {
	v, ok := f.token("#\n")
	if !ok {
		return "", f.format()
	}
	return v, nil
}
func (f *currentKFMTextFrame) labelled(label string) (string, error) {
	v, ok := f.token(" \n")
	if !ok || v != label {
		return "", f.format()
	}
	return f.required()
}
func (f *currentKFMTextFrame) integer(token string) (uint32, error) {

	v, err := strconv.ParseInt(token, 10, 32)
	if err != nil {
		return 0, f.stop("atoi token is outside the qualified signed decimal domain")
	}
	return uint32(int32(v)), nil
}
func (f *currentKFMTextFrame) duration(token string) (uint32, error) {
	for _, c := range token {
		if c != '+' && c != '-' && c != '.' && c != 'e' && c != 'E' && (c < '0' || c > '9') {
			return 0, f.stop("atof token requires an unqualified CRT/locale branch")
		}
	}
	v, err := strconv.ParseFloat(token, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, f.stop("atof token requires an unqualified range or exceptional result")
	}
	if v == 0 {
		for _, c := range token {
			if c == 'e' || c == 'E' {
				break
			}
			if c >= '1' && c <= '9' {
				return 0, f.stop("nonzero atof coefficient underflows the retained conversion")
			}
		}
	}
	out := float32(v)
	if math.IsInf(float64(out), 0) || v != 0 && math.Abs(float64(out)) < 0x1p-126 {
		return 0, f.stop("atof subnormal/underflow/overflow conversion is not qualified")
	}

	prev := float64(math.Nextafter32(out, float32(math.Inf(-1))))
	next := float64(math.Nextafter32(out, float32(math.Inf(1))))
	if math.IsInf(prev, 0) || math.IsInf(next, 0) {
		return 0, f.stop("atof boundary at the largest F32 is not qualified")
	}
	lo, hi := (prev+float64(out))/2, (next+float64(out))/2
	epsilon := 4 * math.Max(math.Abs(math.Nextafter(v, math.Inf(1))-v), math.Abs(v-math.Nextafter(v, math.Inf(-1))))
	if math.Abs(v-lo) <= epsilon || math.Abs(v-hi) <= epsilon {
		return 0, f.stop("atof value is too close to an unqualified F32 rounding boundary")
	}
	return math.Float32bits(out), nil
}
func (f *currentKFMTextFrame) setInterned(dst *currentKFMString, token string) error {
	return dst.replaceInterned(currentNameLiteral(token, token != "NULL"))
}

func (f *currentKFMTextFrame) installAction(s KFMSequence) error {
	f.phase = "text KFM: create action"
	f.action = &currentKFMAction{id: uint16(s.ID), root: uint16(s.Root),
		file: newCurrentKFMName(f.tool.issuer), wireIndex: len(f.metadata.Sequences)}
	f.action.transitions.construct()
	if err := f.action.file.replaceInterned(currentNameLiteral(s.File, true)); err != nil {
		return err
	}
	f.metadata.Sequences = append(f.metadata.Sequences, s)
	if old := f.tool.actions.get(s.ID); old != nil {
		f.phase = "text KFM: release previous action"
		if old.value != nil {
			if err := old.value.destroy(); err != nil {
				return err
			}
		}
		f.phase = "text KFM: replace action"
		old.value = f.action
	} else {
		f.phase = "text KFM: add action"
		if err := f.tool.actions.insert(s.ID, f.action); err != nil {
			return err
		}
	}
	f.action = nil
	return nil
}

func (f *currentKFMTextFrame) installTransition(target, kind, durationBits uint32) (uint32, error) {
	f.phase = "text KFM: find source action"
	from := f.tool.actions.get(f.currentID)
	if from == nil || from.value == nil {
		return 2, nil
	}
	f.phase = "text KFM: create transition"
	f.transition = &currentKFMTransition{kind: kind, durationBits: durationBits, tag: 6}
	if old := from.value.transitions.get(target); old != nil {
		f.phase = "text KFM: release previous transition"
		if old.value != nil && old.value != f.tool.defaults[0] && old.value != f.tool.defaults[1] {
			if err := old.value.destroy(); err != nil {
				return 0, err
			}
		}
		f.phase = "text KFM: replace transition"
		old.value = f.transition
	} else {
		f.phase = "text KFM: add transition"
		if err := from.value.transitions.insert(target, f.transition); err != nil {
			return 0, err
		}
	}
	f.transition = nil
	return 0, nil
}

func (f *currentKFMTextFrame) defaultPaths() error {
	f.phase = "text KFM: read DEFAULTPATHS"
	v, err := f.required()
	if err != nil {
		return err
	}
	mode, err := f.integer(v)
	if err != nil {
		return err
	}
	paths := &KFMTextDefaultPaths{Enabled: mode == 1}
	f.metadata.TextDefaultPaths = paths
	if mode != 1 {
		return nil
	}
	for i, label := range []string{"DEFAULTNIFPATH", "DEFAULTKFPATH"} {
		f.phase = "text KFM: parse " + label + " line"
		if !f.nextLine() {
			return f.format()
		}
		delimiters := "#\n"
		if i == 1 {
			delimiters = "#"
		}
		key, ok := f.token(delimiters)
		if !ok || key != label {
			return f.format()
		}
		value, err := f.required()
		if err != nil {
			return err
		}
		f.defaultToken = value
		if value != "NULL" {
			f.phase = "text KFM: allocate default paths"
			return f.stop("non-NULL default path raw owner is not qualified")
		}
		if i == 0 {
			paths.Model = value
		} else {
			paths.Animation = value
		}
	}
	return nil
}
func (f *currentKFMTextFrame) modelRecord() error {
	f.phase = "text KFM: read MODEL"
	model, err := f.required()
	if err != nil {
		return err
	}
	f.phase = "text KFM: set model"
	if err := f.setInterned(&f.tool.model, model); err != nil {
		return err
	}
	f.metadata.Model = f.tool.model.value
	f.phase = "text KFM: read master"
	master, err := f.required()
	if err != nil {
		return err
	}
	f.phase = "text KFM: set master"
	if err := f.setInterned(&f.tool.master, master); err != nil {
		return err
	}
	f.metadata.Master = f.tool.master.value
	return nil
}
func (f *currentKFMTextFrame) animationRecord() error {
	f.phase = "text KFM: read animation EVENTCODE"
	token, err := f.labelled("EVENTCODE")
	if err != nil {
		return err
	}
	id, err := f.integer(token)
	if err != nil {
		return err
	}
	f.currentID, f.currentIDKnown = id, true
	f.phase = "text KFM: skip action name"
	name, err := f.required()
	if err != nil {
		return err
	}
	f.phase = "text KFM: read KF"
	file, err := f.required()
	if err != nil {
		return err
	}
	f.phase = "text KFM: copy KF token"
	if file == "NULL" {

		return f.stop("NULL KF token reaches native NULL copy source")
	}
	copy(f.kfScratch[:], file)
	f.kfScratch[len(file)] = 0
	f.kfScratch[len(f.kfScratch)-1] = 0
	f.phase = "text KFM: read INDEX"
	rootToken, err := f.labelled("INDEX")
	if err != nil {
		return err
	}
	root, err := f.integer(rootToken)
	if err != nil {
		return err
	}
	return f.installAction(KFMSequence{ID: id, Root: root, Name: name, File: file})
}
func (f *currentKFMTextFrame) transitionRecord() error {
	f.phase = "text KFM: read transition EVENTCODE"
	targetToken, err := f.labelled("EVENTCODE")
	if err != nil {
		return err
	}
	target, err := f.integer(targetToken)
	if err != nil {
		return err
	}
	f.phase = "text KFM: read TYPE"
	typeToken, err := f.labelled("TYPE")
	if err != nil {
		return err
	}
	var kind uint32
	switch typeToken {
	case "BLEND":
	case "MORPH":
		kind = 1
	default:
		return f.format()
	}
	f.phase = "text KFM: read DURATION"
	durationToken, err := f.labelled("DURATION")
	if err != nil {
		return err
	}
	f.phase = "text KFM: convert duration"
	bits, err := f.duration(durationToken)
	if err != nil {
		return err
	}
	f.phase = "text KFM: resolve current action"
	if !f.currentIDKnown {
		return f.stop("TRANSITION reaches uninitialized native current action")
	}
	if _, err := f.installTransition(target, kind, bits); err != nil {
		return err
	}
	f.phase = "text KFM: read INTERMEDIATEANIMS"
	intermediateToken, err := f.labelled("INTERMEDIATEANIMS")
	if err != nil {
		return err
	}
	count, err := f.integer(intermediateToken)
	if err != nil {
		return err
	}
	if count != 0 {
		f.phase = "text KFM: resolve transition chain"
		return f.stop("nonempty intermediate list owner is not qualified")
	}
	f.phase = "text KFM: read TEXTKEYPAIRS"
	pairToken, err := f.labelled("TEXTKEYPAIRS")
	if err != nil {
		return err
	}
	pairs, err := f.integer(pairToken)
	if err != nil {
		return err
	}
	if pairs != 0 {
		f.phase = "text KFM: read first text key"
		return f.stop("nonempty text-pair owner is not qualified")
	}

	if n := f.tool.actions.get(f.currentID); n != nil && n.value != nil {
		at := n.value.wireIndex
		if at < 0 || at >= len(f.metadata.Sequences) {
			return f.stop("action lost its authored metadata position")
		}
		s := &f.metadata.Sequences[at]
		s.Transitions = append(s.Transitions, KFMTransition{Target: target, Kind: kind, ValueBits: bits,
			TextSource: &KFMTextTransition{Kind: typeToken, DurationToken: durationToken}})
	}
	return nil
}
func (f *currentKFMTextFrame) finish() (*KFMManager, error) {
	f.phase = "text KFM: release default buffers"

	f.phase = "text KFM: finalize"
	for a := f.tool.actions.first(); a != nil; a = f.tool.actions.next(a) {
		if a.value == nil {
			return nil, f.stop("finalizer reached a NULL action")
		}
		for t := a.value.transitions.first(); t != nil; t = a.value.transitions.next(t) {
			if t.value == nil || t.value.kind > 1 || t.value.chainsCount != 0 || t.value.pairsCount != 0 {
				return nil, f.stop("finalizer reached an unqualified transition graph")
			}
		}
	}
	f.finalized = true
	f.metadata.FooterEnd = f.offset
	f.phase = "text KFM: complete"
	return f.metadata, nil
}
func (f *currentKFMTextFrame) decode() (*KFMManager, error) {
	for {
		f.phase = "text KFM: read line"
		if !f.nextLine() {
			return f.finish()
		}
		f.phase = "text KFM: record token"
		record, ok := f.token("#\n")
		if !ok || record[0] == ';' {
			continue
		}
		var err error
		switch record {
		case "END_KFM_FILE":
			return f.finish()
		case "DEFAULTPATHS":
			err = f.defaultPaths()
		case "MODEL":
			err = f.modelRecord()
		case "ANIMATION":
			err = f.animationRecord()
		case "\tTRANSITION":
			err = f.transitionRecord()
		case "LAYERGROUP":
			f.phase = "text KFM: layer group"
			err = f.stop("populated group source owner is not qualified")
		default:
			err = f.format()
		}
		if err != nil {
			return nil, err
		}
	}
}
