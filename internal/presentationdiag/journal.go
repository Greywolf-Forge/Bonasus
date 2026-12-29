// SPDX-License-Identifier: MIT
package presentationdiag

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode/utf8"
)

const DefaultMaxGroups = 1024
const MaxTextBytes = 512

type Action string

const (
	Stopped            Action = "controlled_stop"
	Isolated           Action = "isolated"
	KeptSnapshot       Action = "same_generation_snapshot"
	ObservedLimitation Action = "observed_limitation"
)

type LimitationDisposition string

const (
	ShapeOmitted       LimitationDisposition = "shape_omitted"
	EffectOmitted      LimitationDisposition = "effect_omitted"
	BaseShaderReturned LimitationDisposition = "base_shader_returned"
	ErrorTextureBound  LimitationDisposition = "error_texture_bound"
)

func validLimitationDisposition(d LimitationDisposition) bool {
	return d == ShapeOmitted || d == EffectOmitted || d == BaseShaderReturned || d == ErrorTextureBound
}

type Owner struct {
	Kind        string
	Incarnation uint32
	Serial      uint64
	Generation  uint64
	Member      int
}

type Point struct {
	Known bool
	X, Y  int
}

type Moment struct {
	TurnKnown    bool
	Turn         int64
	TurnRevision uint64
	FrameKnown   bool
	Frame        uint64
}

type Event struct {
	Family      string
	Operation   string
	Source      string
	AssetSHA256 string
	ObjectKnown bool
	Object      uint32
	Controller  string
	Callsite    string
	Owner       Owner
	Plot        Point
	At          Moment
	Prefix      string
	Isolation   string
	Action      Action
	Disposition LimitationDisposition `json:",omitempty"`
	Cause       string
}

type Group struct {
	Fingerprint   string
	Count         uint64
	Stopped       uint64
	Isolated      uint64
	Snapshots     uint64
	Limitations   uint64 `json:",omitempty"`
	First         Event
	Last          Event
	TextTruncated bool
}

type Summary struct {
	Schema                string
	Policy                string
	Status                string
	Total                 uint64
	First                 Moment
	Last                  Moment
	Groups                []Group
	UntrackedOccurrences  uint64
	FirstUntracked        *Event
	CounterSaturated      bool
	Terminal              string
	TerminalSHA256        string
	TerminalTruncated     bool
	JournalError          string
	JournalErrorSHA256    string
	JournalErrorTruncated bool
}

type Journal struct {
	mu             sync.Mutex
	out            io.Writer
	policy         Policy
	maxGroups      int
	groups         []Group
	byKey          map[string]int
	total          uint64
	untracked      uint64
	firstUntracked *Event
	first, last    Moment
	stopped        bool
	saturated      bool
	writeErr       error
	closed         bool
	final          Summary
}

var ErrClosed = errors.New("presentation diagnostic journal is closed")

func NewJournal(out io.Writer, policy Policy, maxGroups int) (*Journal, error) {
	if out == nil || maxGroups <= 0 {
		return nil, errors.New("presentation journal requires a writer and a positive group budget")
	}
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	j := &Journal{out: out, policy: policy, maxGroups: maxGroups, byKey: make(map[string]int)}
	if err := j.write(struct {
		Type         string
		Schema       string
		Policy       string
		MaxGroups    int
		MaxTextBytes int
	}{"header", "x5.presentation-diagnostics.v1", policy.String(), maxGroups, MaxTextBytes}); err != nil {
		return nil, err
	}
	return j, nil
}

func eventKey(e Event) string {

	h := sha256.New()
	for _, s := range []string{e.Family, e.Operation, e.Source, e.AssetSHA256, e.Controller, e.Callsite, e.Owner.Kind} {
		fmt.Fprintf(h, "%d:", len(s))
		io.WriteString(h, s)
	}
	fmt.Fprintf(h, "/%d/%d/%d/%d/%t/%d", e.Owner.Incarnation, e.Owner.Serial, e.Owner.Generation, e.Owner.Member, e.ObjectKnown, e.Object)
	if e.Disposition != "" {
		fmt.Fprintf(h, "/disposition/%d:%s", len(e.Disposition), e.Disposition)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func clip(s string) (string, bool) {
	if len(s) <= MaxTextBytes {
		return strings.Clone(s), false
	}
	n := MaxTextBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.Clone(s[:n]), true
}

func bounded(e Event) (Event, bool) {

	e.Action = Action(strings.Clone(string(e.Action)))
	e.Disposition = LimitationDisposition(strings.Clone(string(e.Disposition)))
	truncated := false
	for _, p := range []*string{&e.Family, &e.Operation, &e.Source, &e.AssetSHA256, &e.Controller, &e.Callsite, &e.Owner.Kind, &e.Prefix, &e.Isolation, &e.Cause} {
		s, cut := clip(*p)
		*p, truncated = s, truncated || cut
	}
	return e, truncated
}

func (j *Journal) increment(n *uint64) {
	if *n == ^uint64(0) {
		j.saturated = true
		return
	}
	*n++
}

func (j *Journal) write(v any) error {
	if j.writeErr != nil {
		return j.writeErr
	}
	b, err := json.Marshal(v)
	if err == nil {
		b = append(b, '\n')
		var n int
		n, err = j.out.Write(b)
		if err == nil && n != len(b) {
			err = io.ErrShortWrite
		}
	}
	if err != nil {
		j.writeErr = fmt.Errorf("presentation diagnostic journal: %w", err)
	}
	return j.writeErr
}

func (j *Journal) sync() error {
	if j.writeErr == nil {
		if s, ok := j.out.(interface{ Sync() error }); ok {
			if err := s.Sync(); err != nil {
				j.writeErr = fmt.Errorf("sync presentation diagnostic journal: %w", err)
			}
		}
	}
	return j.writeErr
}

func validEvent(e Event) bool {
	if e.Family == "" || e.Operation == "" || e.Callsite == "" {
		return false
	}
	if e.Action == ObservedLimitation {
		return validLimitationDisposition(e.Disposition) && e.Isolation == ""
	}
	return e.Disposition == "" && (e.Action == Stopped || e.Action == Isolated || e.Action == KeptSnapshot)
}

func (j *Journal) Observe(e Event) error {
	if j == nil {
		return errors.New("missing presentation diagnostic journal")
	}
	if !validEvent(e) {
		return errors.New("incomplete presentation diagnostic event")
	}
	key := eventKey(e)
	e, cut := bounded(e)
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return ErrClosed
	}
	if j.total == 0 {
		j.first = e.At
	}
	j.last = e.At
	j.increment(&j.total)
	j.stopped = j.stopped || e.Action == Stopped
	index, seen := j.byKey[key]
	if !seen {
		if len(j.groups) == j.maxGroups {
			j.increment(&j.untracked)
			if j.firstUntracked == nil {
				first := e
				j.firstUntracked = &first
				j.write(struct {
					Type          string
					Fingerprint   string
					Event         Event
					TextTruncated bool
				}{"group_budget_exhausted", key, e, cut})
			}
			return j.writeErr
		}
		index = len(j.groups)
		j.byKey[key] = index
		j.groups = append(j.groups, Group{Fingerprint: key, First: e})
	}
	g := &j.groups[index]
	j.increment(&g.Count)
	g.Last, g.TextTruncated = e, g.TextTruncated || cut
	switch e.Action {
	case Stopped:
		j.increment(&g.Stopped)
	case Isolated:
		j.increment(&g.Isolated)
	case KeptSnapshot:
		j.increment(&g.Snapshots)
	case ObservedLimitation:
		j.increment(&g.Limitations)
	}
	if !seen {
		j.write(struct {
			Type  string
			Group Group
		}{"first", *g})
		if j.total == 1 {
			j.sync()
		}
	}
	return j.writeErr
}

func (j *Journal) summary(terminal error) Summary {
	s := Summary{Schema: "x5.presentation-diagnostics-summary.v1", Policy: j.policy.String(),
		Status: "NO_OBSERVATIONS", Total: j.total, First: j.first, Last: j.last,
		Groups: append([]Group(nil), j.groups...), UntrackedOccurrences: j.untracked,
		CounterSaturated: j.saturated}
	if j.firstUntracked != nil {
		e := *j.firstUntracked
		s.FirstUntracked = &e
	}
	if j.total != 0 {
		s.Status = "DEGRADED"
	}
	if j.stopped || j.untracked != 0 || j.saturated || terminal != nil || j.writeErr != nil {
		s.Status = "UNKNOWN"
	}
	if terminal != nil {
		text := terminal.Error()
		s.Terminal, s.TerminalTruncated = clip(text)
		sum := sha256.Sum256([]byte(text))
		s.TerminalSHA256 = hex.EncodeToString(sum[:])
	}
	if j.writeErr != nil {
		text := j.writeErr.Error()
		s.JournalError, s.JournalErrorTruncated = clip(text)
		sum := sha256.Sum256([]byte(text))
		s.JournalErrorSHA256 = hex.EncodeToString(sum[:])
	}
	return s
}

func (j *Journal) Finish(terminal error) (Summary, error) {
	if j == nil {
		return Summary{}, errors.New("missing presentation diagnostic journal")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.closed {
		j.final = j.summary(terminal)
		j.write(struct {
			Type    string
			Summary Summary
		}{"final", j.final})
		j.sync()
		if j.writeErr != nil {
			j.final = j.summary(terminal)
		}
		j.closed = true
	}
	s := j.final
	s.Groups = append([]Group(nil), s.Groups...)
	if s.FirstUntracked != nil {
		e := *s.FirstUntracked
		s.FirstUntracked = &e
	}
	return s, j.writeErr
}

func (j *Journal) Policy() Policy { return j.policy }
