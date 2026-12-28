package formation

import "errors"

type Sighting struct {
	Epoch, After, Generation uint64
	Members                  int
}
type unitTravel struct {
	epoch, generation uint64
	members           map[int]*TravelQueue
}

type TravelScene struct {
	units                      map[uint64]*unitTravel
	live                       map[uint64]unitLifetime
	feed                       *UnitPresentationFeed
	mark, lastSerial, lastBody uint64
	failed                     error
}

func (s *TravelScene) prune(sight map[uint64]Sighting) {
	for id, u := range s.units {
		v, ok := sight[id]
		if !ok || u.epoch != v.Epoch || u.generation != v.Generation {
			delete(s.units, id)
			continue
		}
		for n := range u.members {
			if n >= v.Members {
				delete(u.members, n)
			}
		}
		if len(u.members) == 0 {
			delete(s.units, id)
		}
	}
}

func (s *TravelScene) travel(sight map[uint64]Sighting, mark uint64, events []Travel, wrap [2]int, visible func([2]int) bool) error {
	for i, e := range events {
		v, ok := sight[e.Serial]
		if !ok || mark-uint64(len(events)-i-1) <= v.After {
			continue
		}
		if timing := e.Execute; timing != nil {
			u := s.units[e.Serial]
			if u == nil {
				continue
			}
			if !finite(timing.MaxSpeed) || timing.MaxSpeed <= 0 || !finite(timing.Seconds) || timing.Seconds < 0 || !finite(timing.Pad) {
				return errors.New("invalid SDK ExecuteMove timing")
			}
			var longest float32
			for _, q := range u.members {
				longest = max(longest, q.fullDuration())
			}
			if timing.Quick || float64(longest)/float64(timing.MaxSpeed) > float64(timing.Seconds+timing.Pad) {
				duration := max(float32(.01), timing.Seconds)
				if timing.Quick {
					duration *= .4
				}
				for _, q := range u.members {
					q.rescale(duration)
				}
			}
			continue
		}
		if !visible(e.FromPlot) || !visible(e.ToPlot) {
			delete(s.units, e.Serial)
			continue
		}
		if len(e.From) != len(e.To) {
			return errors.New("inconsistent unit movement member counts")
		}
		period := [2]float32{float32(wrap[0]) * e.PlotSize, float32(wrap[1]) * e.PlotSize}
		for n, to := range e.To[:min(len(e.To), v.Members)] {
			u := s.units[e.Serial]
			if u == nil {
				if s.units == nil {
					s.units = make(map[uint64]*unitTravel)
				}
				u = &unitTravel{epoch: v.Epoch, generation: v.Generation, members: make(map[int]*TravelQueue)}
				s.units[e.Serial] = u
			}
			q := u.members[n]
			if q == nil {
				q = new(TravelQueue)
				u.members[n] = q
			}
			if e.Place {
				q.Position(to)
			} else if err := q.Append(e.From[n], to, e.Speed, period); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *TravelScene) Advance(delta float64, draw func(uint64, int, Figure, bool) error) error {
	if s.failed != nil {
		return s.failed
	}
	for id, u := range s.units {
		for n, q := range u.members {
			pose, ok, err := q.Advance(delta)
			if err != nil {
				return err
			}
			if ok {
				running := len(q.steps) != 0 && float32(q.steps[0].duration) > float32(.1) && !q.steps[0].placement
				if err := draw(id, n, pose, running); err != nil {
					return err
				}
			}
			if len(q.steps) == 0 {
				delete(u.members, n)
			}
		}
		if len(u.members) == 0 {
			delete(s.units, id)
		}
	}
	return nil
}
