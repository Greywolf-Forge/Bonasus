package gfc

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"
)

type ActivityRef struct{ Screen, Allocation uint64 }

type ActivityClass uint8

const (
	ActivityUnresolved ActivityClass = iota
	ActivityScreenRoot
	ActivityTable
	ActivitySimpleTable
	ActivityTextList
)

type ActivityDescriptor struct {
	Ref, Parent                   ActivityRef
	Activation                    uint64
	Flags                         uint32
	HitTest                       int32
	Class                         ActivityClass
	Shown, Disabled, ScreenActive bool
}

type ActivityKind uint8

const (
	ActivityRootCreate ActivityKind = iota + 1
	ActivityAttach
	ActivityReparent
	ActivityShowWrite
	ActivityDisabledWrite
	ActivityHitTestWrite
	ActivitySiblingOrder
	ActivityPolicyWrite
	ActivityFocusRequest
	ActivityRetireBranch
	ActivityScreenShow
	ActivityScreenHide
	ActivityRootRetire
	ActivityOwnerRetire
)

type ActivityOp struct {
	Node           ActivityDescriptor
	Target, Parent ActivityRef
	Flags          uint32
	Kind           ActivityKind
	Reason         uint8
	Value          bool
}

var (
	ErrActivityCapacity = errors.New("GFC activity authored capacity exhausted")
	ErrActivityRange    = errors.New("GFC activity frame range is unavailable or stale")
	ErrActivityRetired  = errors.New("GFC activity owner is retired")
)

type activityRecord struct {
	op       ActivityOp
	next     *activityRecord
	sequence uint64
}

type activityFeed struct {
	mu                                 sync.Mutex
	limit, used                        uint64
	sequence, acknowledged             uint64
	head, tail, retained               *activityRecord
	readers                            uint64
	pendingHead, pendingTail           *activityRecord
	pendingCount                       uint64
	pendingErr                         error
	active, retired, hasAcknowledgment bool
	terminal                           activityRecord
}

const activityRecordBytes = uint64(unsafe.Sizeof(activityRecord{}))
const activityFeedBytes = uint64(unsafe.Sizeof(activityFeed{}))

func (o *Owner) ConfigureActivity(byteLimit uint64) error {
	if o.activityStarted || o.active || o.view.Load() != nil || o.activity != nil {
		return errors.New("GFC activity must be configured before the first transaction or publication")
	}
	if byteLimit < activityFeedBytes {
		return fmt.Errorf("GFC activity budget %d is below its reserved storage %d", byteLimit, activityFeedBytes)
	}
	o.activity = &activityFeed{limit: byteLimit, used: activityFeedBytes}
	return nil
}

func (q *activityFeed) begin() error {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.retired {
		return ErrActivityRetired
	}
	if q.active {
		return errors.New("nested GFC activity transaction")
	}
	q.active = true
	return nil
}

func (q *activityFeed) failure() error {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pendingErr
}

func (q *activityFeed) reject(err error) error {
	if q == nil || err == nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.active || q.retired {
		return err
	}
	if q.pendingErr == nil {
		q.pendingErr = err
	}
	return q.pendingErr
}

func (q *activityFeed) admit(count uint64) error {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.admitLocked(count)
}

func (q *activityFeed) admitLocked(count uint64) error {
	if q.pendingErr != nil {
		return q.pendingErr
	}
	if !q.active || q.retired {
		return ErrActivityRetired
	}

	if count > math.MaxUint64-1-q.sequence-q.pendingCount || count > (q.limit-q.used)/activityRecordBytes {
		q.pendingErr = ErrActivityCapacity
		return q.pendingErr
	}
	return nil
}

func (q *activityFeed) append(op ActivityOp) error {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := q.admitLocked(1); err != nil {
		return err
	}
	r := &activityRecord{op: op}
	q.used += activityRecordBytes
	q.pendingCount++
	if q.pendingTail == nil {
		q.pendingHead = r
	} else {
		q.pendingTail.next = r
	}
	q.pendingTail = r
	return nil
}

func (q *activityFeed) finish(success bool) (sequence uint64, changed bool, err error) {
	if q == nil {
		return 0, false, nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.active {
		return q.sequence, false, nil
	}
	if success {
		err = q.pendingErr
	}
	if !success || err != nil {
		q.used -= q.pendingCount * activityRecordBytes
	} else if q.pendingHead != nil {
		for p := q.pendingHead; p != nil; p = p.next {
			q.sequence++
			p.sequence = q.sequence
		}
		q.joinLocked(q.pendingHead, q.pendingTail)
		changed = true
	}
	q.pendingHead, q.pendingTail = nil, nil
	q.pendingCount, q.pendingErr, q.active = 0, nil, false
	return q.sequence, changed, err
}

func (q *activityFeed) joinLocked(first, last *activityRecord) {
	if q.tail != nil {
		q.tail.next = first
	}
	if q.head == nil {
		q.head = first
	}
	if q.retained == nil {
		q.retained = first
	}
	q.tail = last
}

func (q *activityFeed) retire() (sequence uint64, changed bool) {
	if q == nil {
		return 0, false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.retired {
		return q.sequence, false
	}
	q.used -= q.pendingCount * activityRecordBytes
	q.pendingHead, q.pendingTail = nil, nil
	q.pendingCount, q.pendingErr, q.active = 0, nil, false
	q.retired = true
	q.sequence++
	q.terminal = activityRecord{op: ActivityOp{Kind: ActivityOwnerRetire}, sequence: q.sequence}
	q.joinLocked(&q.terminal, &q.terminal)
	return q.sequence, true
}

func (f *Frame) ActivitySequence() uint64 {
	if f == nil {
		return 0
	}
	return f.activitySequence
}

func (f *Frame) activityRange(previous *Frame) (*activityFeed, uint64, error) {
	if f == nil || f.source == nil || f.source.activity == nil {
		return nil, 0, ErrActivityRange
	}
	var start uint64
	if previous != nil {
		if !f.SameOwner(previous) {
			return nil, 0, ErrActivityRange
		}
		start = previous.activitySequence
	}
	if start > f.activitySequence {
		return nil, 0, ErrActivityRange
	}
	return f.source.activity, start, nil
}

func (f *Frame) ActivitySince(previous *Frame, visit func(uint64, ActivityOp) error) error {
	q, start, err := f.activityRange(previous)
	if err != nil {
		return err
	}
	if visit == nil {
		return errors.New("nil GFC activity visitor")
	}
	q.mu.Lock()
	if start < q.acknowledged || f.activitySequence > q.sequence || (previous == nil && q.hasAcknowledgment) {
		q.mu.Unlock()
		return ErrActivityRange
	}
	if start == f.activitySequence {
		q.mu.Unlock()
		return nil
	}
	first := q.head
	for first != nil && first.sequence <= start {
		first = first.next
	}
	if first == nil || first.sequence != start+1 || q.readers == math.MaxUint64 {
		q.mu.Unlock()
		return ErrActivityRange
	}
	q.readers++
	q.mu.Unlock()
	defer func() {
		q.mu.Lock()
		q.readers--
		q.trimLocked()
		q.mu.Unlock()
	}()
	for p := first; ; p = p.next {
		if p == nil {
			return ErrActivityRange
		}
		if err := visit(p.sequence, p.op); err != nil {
			return err
		}
		if p.sequence == f.activitySequence {
			return nil
		}
	}
}

func (f *Frame) AckActivity(previous *Frame) error {
	q, start, err := f.activityRange(previous)
	if err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if start != q.acknowledged || f.activitySequence > q.sequence || (previous == nil && q.hasAcknowledgment) {
		return ErrActivityRange
	}
	if start == f.activitySequence {
		q.hasAcknowledgment = true
		return nil
	}
	p := q.head
	for p != nil && p.sequence < f.activitySequence {
		p = p.next
	}
	if p == nil || p.sequence != f.activitySequence {
		return ErrActivityRange
	}
	q.head = p.next
	q.acknowledged = f.activitySequence
	q.hasAcknowledgment = true
	q.trimLocked()
	return nil
}

func (q *activityFeed) trimLocked() {
	if q.readers != 0 {
		return
	}
	for q.retained != q.head {
		p := q.retained
		q.retained = p.next
		p.next = nil
		if p != &q.terminal {
			q.used -= activityRecordBytes
		}
	}
	if q.head == nil {
		q.tail = nil
	}
}
