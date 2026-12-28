package gfc

import "errors"

var (
	ErrManagerQueueBorrow = errors.New("manager queue mutation during an owned slot borrow")
	ErrManagerQueueActive = errors.New("manager queue teardown before owner call-stack unwind")
	ErrManagerQueueValue  = errors.New("manager queue adapter returned no owned value")
)

type ManagerEnvelope interface {
	CloneEnvelope() (ManagerEnvelope, error)
	AcquireDelivery() (ManagerDelivery, error)
	ReleaseEnvelope() error
}

type ManagerDelivery interface {
	Attached() (bool, error)
	Dispatch() (uint32, error)
	ReleaseDelivery() error
}

type ManagerQueueHooks struct {
	Current func() (bool, error)
	Wake    func() error

	CleanupDelivery func() error
}

type ManagerQueue struct {
	hooks    ManagerQueueHooks
	pending  []ManagerEnvelope
	borrowed bool
	active   int
}

func NewManagerQueue(hooks ManagerQueueHooks) *ManagerQueue {
	return &ManagerQueue{hooks: hooks}
}
func (q *ManagerQueue) Pending() int { return len(q.pending) }
func (q *ManagerQueue) Active() bool { return q.active != 0 }
func (q *ManagerQueue) current() (bool, error) {
	if q.hooks.Current == nil {
		return true, nil
	}
	return q.hooks.Current()
}

func (q *ManagerQueue) Post(makeLocal func() (ManagerEnvelope, error)) (published bool, err error) {
	if q.borrowed {
		return false, ErrManagerQueueBorrow
	}
	if makeLocal == nil {
		return false, ErrManagerQueueValue
	}
	live, err := q.current()
	if err != nil || !live {
		return false, err
	}
	q.active++
	defer func() { q.active-- }()
	local, err := makeLocal()
	if local == nil {
		if err == nil {
			err = ErrManagerQueueValue
		}
		return false, err
	}
	if err == nil {
		live, err = q.current()
		if err == nil && live {
			published, err = q.copyToQueue(local)
		}
	}

	err = errors.Join(err, local.ReleaseEnvelope())
	live, after := q.current()
	err = errors.Join(err, after)
	if err != nil || !live || !published {
		return published, err
	}
	if q.hooks.Wake != nil {
		err = q.hooks.Wake()
	}
	_, after = q.current()
	return published, errors.Join(err, after)
}

func (q *ManagerQueue) copyToQueue(local ManagerEnvelope) (published bool, err error) {
	q.borrowed = true
	defer func() { q.borrowed = false }()
	owned, err := local.CloneEnvelope()
	if owned == nil {
		if err == nil {
			err = ErrManagerQueueValue
		}
		return false, err
	}
	if err == nil {
		var live bool
		live, err = q.current()
		if err == nil && live {
			q.pending = append(q.pending, owned)
			return true, nil
		}
	}

	return false, errors.Join(err, owned.ReleaseEnvelope())
}

func (q *ManagerQueue) take() (delivery ManagerDelivery, popped bool, err error) {
	q.borrowed = true
	defer func() { q.borrowed = false }()
	front := q.pending[0]
	delivery, err = front.AcquireDelivery()
	if err != nil || delivery == nil {
		if err == nil {
			err = ErrManagerQueueValue
		}
		return delivery, false, err
	}
	err = front.ReleaseEnvelope()
	q.pending[0] = nil
	q.pending = q.pending[1:]
	return delivery, true, err
}

func (q *ManagerQueue) deliverOne() (err error) {
	delivery, popped, err := q.take()
	if delivery == nil {
		return err
	}
	defer func() {

		if popped && q.hooks.CleanupDelivery != nil {
			err = errors.Join(err, q.hooks.CleanupDelivery())
		}
		err = errors.Join(err, delivery.ReleaseDelivery())
	}()
	if err != nil {
		return err
	}
	live, err := q.current()
	if err != nil || !live {
		return err
	}
	attached, err := delivery.Attached()
	if err != nil {
		return err
	}
	live, err = q.current()
	if err != nil || !live || !attached {
		return err
	}
	_, err = delivery.Dispatch()
	return err
}

func (q *ManagerQueue) Visit() (complete bool, err error) {
	if q.borrowed {
		return false, ErrManagerQueueBorrow
	}
	q.active++
	defer func() { q.active-- }()
	for {
		live, err := q.current()
		if err != nil || !live {
			return false, err
		}
		if len(q.pending) == 0 {
			return true, nil
		}
		err = q.deliverOne()
		live, after := q.current()
		err = errors.Join(err, after)
		if err != nil || !live {
			return false, err
		}

	}
}

func (q *ManagerQueue) DiscardPending() (err error) {
	if q.borrowed {
		return ErrManagerQueueBorrow
	}
	if q.active != 0 {
		return ErrManagerQueueActive
	}
	q.active++
	defer func() { q.active-- }()
	for len(q.pending) != 0 {
		func() {
			q.borrowed = true
			defer func() { q.borrowed = false }()
			last := len(q.pending) - 1
			err = errors.Join(err, q.pending[last].ReleaseEnvelope())
			q.pending[last] = nil
			q.pending = q.pending[:last]
		}()
	}
	q.pending = nil
	return err
}
