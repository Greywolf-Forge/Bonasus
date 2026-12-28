// SPDX-License-Identifier: MIT

package nap

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type KFMTextDefaultPaths struct {
	Enabled          bool
	Model, Animation string
}

type KFMTextTransition struct {
	Kind                   string
	DurationToken          string
	IntermediateAnimations []uint32
}

type kfmTextFields struct {
	rest string
	err  error
}

func (f *kfmTextFields) field() string {
	if f.err != nil {
		return ""
	}
	value, rest, _ := strings.Cut(f.rest, "#")
	f.rest = rest
	if value == "" {
		f.err = errors.New("missing field")
	}
	return value
}

func (f *kfmTextFields) labelled(prefix string) string {
	v := f.field()
	if f.err != nil {
		return ""
	}
	v, ok := strings.CutPrefix(v, prefix)
	if !ok || v == "" {
		f.err = fmt.Errorf("expected %s field", strings.TrimSpace(prefix))
	}
	return v
}

func (f *kfmTextFields) number(v string) uint32 {
	if f.err != nil {
		return 0
	}
	n, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		f.err = fmt.Errorf("invalid unsigned KFM integer %q", v)
	}
	return uint32(n)
}

func (f *kfmTextFields) count(prefix string, minimum int) int {
	n := f.number(f.labelled(prefix))

	if f.err == nil && uint64(n) > uint64(len(f.rest)/minimum) {
		f.err = fmt.Errorf("%s count exceeds remaining text", strings.TrimSpace(prefix))
	}
	if f.err != nil {
		return 0
	}
	return int(n)
}

func (f *kfmTextFields) end() error {
	if f.err != nil {
		return f.err
	}
	if f.rest != "" {
		return errors.New("unexpected trailing fields")
	}
	return nil
}

func kfmTextTransition(f *kfmTextFields) (KFMTransition, error) {
	t := KFMTransition{TextSource: &KFMTextTransition{}}
	t.Target = f.number(f.labelled("EVENTCODE "))
	t.TextSource.Kind = f.labelled("TYPE ")
	switch t.TextSource.Kind {
	case "BLEND":
		t.Kind = 0
	case "MORPH":
		t.Kind = 1
	default:
		return t, fmt.Errorf("unsupported text transition type %q", t.TextSource.Kind)
	}
	t.TextSource.DurationToken = f.labelled("DURATION ")
	duration, err := strconv.ParseFloat(t.TextSource.DurationToken, 64)
	if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration < 0 || duration > math.MaxFloat32 {
		return t, errors.New("invalid text transition duration")
	}

	t.ValueBits = math.Float32bits(float32(duration))
	n := f.count("INTERMEDIATEANIMS ", 1)
	t.TextSource.IntermediateAnimations = make([]uint32, n)
	if n != 0 {
		t.Kind = 3
	}
	for i := range t.TextSource.IntermediateAnimations {
		t.TextSource.IntermediateAnimations[i] = f.number(f.field())
	}
	n = f.count("TEXTKEYPAIRS ", 2)
	t.TextPairs = make([][2]string, n)
	for i := range t.TextPairs {
		t.TextPairs[i] = [2]string{f.field(), f.field()}
	}
	return t, f.end()
}

func decodeKFMText(payload []byte, fileSize int) (*KFMManager, error) {
	if bytes.IndexByte(payload, 0) >= 0 {
		return nil, errors.New("NUL in text KFM")
	}
	m := &KFMManager{Version: "1.0"}
	remaining := string(payload)
	lineNumber := 1
	nextLine := func() (string, bool) {
		if remaining == "" {
			return "", false
		}
		line, rest, _ := strings.Cut(remaining, "\n")
		remaining = rest
		lineNumber++
		return strings.TrimSuffix(line, "\r"), true
	}
	fail := func(err error) (*KFMManager, error) {
		return nil, fmt.Errorf("KFM 1.0 line %d: %w", lineNumber, err)
	}
	ids := map[uint32]bool{}
	ended := false
	modelSeen := false
	for {
		line, ok := nextLine()
		if !ok {
			break
		}
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		if ended {
			return fail(errors.New("data after END_KFM_FILE"))
		}
		f := kfmTextFields{rest: line}
		kind := f.field()
		switch kind {
		case "END_KFM_FILE":
			ended = true
		case "DEFAULTPATHS":
			if m.TextDefaultPaths != nil {
				return fail(errors.New("duplicate DEFAULTPATHS"))
			}
			mode := f.field()
			if err := f.end(); err != nil {
				return fail(err)
			}
			if mode != "0" && mode != "1" {
				return fail(errors.New("invalid DEFAULTPATHS switch"))
			}
			m.TextDefaultPaths = &KFMTextDefaultPaths{Enabled: mode == "1"}
			if mode == "1" {
				for i, label := range []string{"DEFAULTNIFPATH", "DEFAULTKFPATH"} {
					line, ok := nextLine()
					if !ok {
						return fail(fmt.Errorf("missing %s", label))
					}
					p := kfmTextFields{rest: line}
					if p.field() != label {
						return fail(fmt.Errorf("expected %s", label))
					}
					value := p.field()
					if err := p.end(); err != nil {
						return fail(err)
					}
					if i == 0 {
						m.TextDefaultPaths.Model = value
					} else {
						m.TextDefaultPaths.Animation = value
					}
				}
			}
		case "MODEL":
			if modelSeen {
				return fail(errors.New("duplicate MODEL"))
			}
			modelSeen = true
			m.Model, m.Master = f.field(), f.field()
		case "ANIMATION":
			s := KFMSequence{ID: f.number(f.labelled("EVENTCODE "))}
			s.Name, s.File = f.field(), f.field()
			s.Root = f.number(f.labelled("INDEX "))
			if f.err == nil && ids[s.ID] {
				return fail(fmt.Errorf("duplicate sequence ID %d", s.ID))
			}
			ids[s.ID] = true
			m.Sequences = append(m.Sequences, s)
		case "\tTRANSITION":
			if len(m.Sequences) == 0 {
				return fail(errors.New("transition without an animation"))
			}
			t, err := kfmTextTransition(&f)
			if err != nil {
				return fail(err)
			}
			s := &m.Sequences[len(m.Sequences)-1]
			s.Transitions = append(s.Transitions, t)
		default:
			return fail(fmt.Errorf("unsupported record %q", kind))
		}
		if err := f.end(); err != nil {
			return fail(err)
		}
	}
	if !ended || m.Model == "" || m.Master == "" {
		return fail(errors.New("incomplete text KFM"))
	}
	for _, s := range m.Sequences {
		for _, t := range s.Transitions {
			if !ids[t.Target] {
				return nil, fmt.Errorf("KFM 1.0 sequence %d has unknown transition target %d", s.ID, t.Target)
			}
			for _, id := range t.TextSource.IntermediateAnimations {
				if !ids[id] {
					return nil, fmt.Errorf("KFM 1.0 sequence %d has unknown intermediate animation %d", s.ID, id)
				}
			}
		}
	}
	m.FooterEnd = fileSize
	return m, nil
}
