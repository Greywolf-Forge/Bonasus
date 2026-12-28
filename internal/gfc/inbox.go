package gfc

import (
	"bonasusx5/internal/async"
	"sync/atomic"
	"time"
)

type Inbox struct {
	*async.Inbox[Input]
	timed atomic.Bool
}

func NewInbox() *Inbox                  { return &Inbox{Inbox: async.NewInbox[Input]()} }
func (q *Inbox) TimePosts(enabled bool) { q.timed.Store(enabled) }
func (q *Inbox) Post(v Input) {
	if v.PrivateScene != nil {
		pointer := *v.PrivateScene
		v.PrivateScene = &pointer
	}
	if q.timed.Load() {
		v.posted = time.Now()
	}
	q.Inbox.Post(v)
}
func (v Input) PostedAt() time.Time { return v.posted }
