package gfc

import "sync"

type Interaction struct {
	Inbox    *Inbox
	prepared chan struct{}
	stop     chan struct{}
	once     sync.Once
}

func NewInteraction() *Interaction {
	return &Interaction{Inbox: NewInbox(), prepared: make(chan struct{}), stop: make(chan struct{})}
}
func (i *Interaction) Ready() <-chan struct{} { return i.prepared }
func (i *Interaction) Stop()                  { i.once.Do(func() { close(i.stop) }) }

func (i *Interaction) Serve(dispatch func(Input) error) error {
	close(i.prepared)
	drain := func() error {
		for _, ev := range i.Inbox.Take() {
			if err := dispatch(ev); err != nil {
				return err
			}
		}
		return nil
	}
	for {
		select {
		case <-i.stop:
			return drain()
		case <-i.Inbox.Ready():
			if err := drain(); err != nil {
				return err
			}
		}
	}
}
