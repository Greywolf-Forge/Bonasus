//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
)

type offerParties struct{ from, other int32 }
type offerToggle struct {
	offerParties
	item, data int32
}
type offerClear struct{ offerParties }

func offerSender(p gamecore.Provider, other int) (*services, offerParties, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, offerParties{}, err
	}
	current, err := readDealPlayer(p, nil)
	if err != nil || current == -1 {
		return nil, offerParties{}, err
	}
	from, err := readDealPlayer(p, nil)
	if err != nil {
		return nil, offerParties{}, err
	}
	if other < math.MinInt32 || other > math.MaxInt32 {
		return nil, offerParties{}, errors.New("offer participant exceeds SDK integer range")
	}
	return h, offerParties{int32(from), int32(other)}, nil
}

func QueueDiplomacyClear(p gamecore.Provider, counterpart int) error {
	h, pair, err := offerSender(p, counterpart)
	if h == nil {
		return err
	}
	h.transport.enqueue(localMessage{app: offerClear{pair}})
	return nil
}

func QueueDiplomacyToggle(p gamecore.Provider, counterpart, item, data int) error {
	h, pair, err := offerSender(p, counterpart)
	if h == nil {
		return err
	}
	if item < math.MinInt32 || item > math.MaxInt32 || data < math.MinInt32 || data > math.MaxInt32 {
		return errors.New("offer item exceeds SDK integer range")
	}
	h.transport.enqueue(localMessage{app: offerToggle{pair, int32(item), int32(data)}})
	return nil
}

func (m offerClear) execute(p gamecore.Provider) error {
	screen := activeClient.Load().host.diploScreen
	if screen == nil {
		return nil
	}
	state := screen.latest.Load()
	if state == nil || !state.open {
		return nil
	}

	for _, id := range [...]int32{m.from, m.other} {
		active, err := readDealPlayer(p, nil)
		if err != nil {
			return err
		}
		if id == int32(active) {
			continue
		}
		current := activeClient.Load().host.diploScreen
		if current == nil {
			return nil
		}
		partner := current.latest.Load()
		if partner == nil || partner.counterpart != int(id) {
			return nil
		}
	}
	screen = activeClient.Load().host.diploScreen
	if screen == nil {
		return nil
	}
	if screen.ClearOffers == nil {
		return errors.New("missing diplomacy offer clear receiver")
	}
	return screen.ClearOffers()
}

func (m offerToggle) execute(_ gamecore.Provider) error {
	screen := activeClient.Load().host.diploScreen
	if screen == nil {
		return nil
	}
	if screen.ToggleOffer == nil {
		return errors.New("missing diplomacy offer toggle receiver")
	}
	return screen.ToggleOffer(int(m.from), int(m.other), int(m.item), int(m.data))
}
