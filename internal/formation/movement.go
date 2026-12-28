package formation

import (
	"errors"
	"math"
)

type Travel struct {
	Serial           uint64
	Execute          *MoveTiming
	Place            bool
	FromPlot, ToPlot [2]int
	PlotSize         float32
	From, To         []Figure
	Speed            float32
}

type MoveTiming struct {
	Seconds, Pad, MaxSpeed float32
	Quick                  bool
}

type Movement struct {
	start, target Figure
	speed         float32
	controls      [7][3]float32
	count         int
	duration      float64
	placement     bool
	period        [2]float32
	ground        bool
	bank          float32
}

func newMovement(start, target Figure, speed float32, period [2]float32) (Movement, error) {
	return NewSourceMovement(start, target, speed, period, true, 0)
}

type TravelQueue struct {
	steps   []Movement
	elapsed float64
}

func (q *TravelQueue) Append(from, to Figure, speed float32, period [2]float32) error {
	n := len(q.steps)
	if n > 0 {
		from = q.steps[n-1].target
	}
	previous := -1
	var join Movement
	for i := n - 1; i >= 0; i-- {
		prev := q.steps[i]
		if prev.placement {
			continue
		}
		mid := SourceMovementMidYaw(from, to, period)
		endpoint := prev.target
		endpoint.Yaw = SourceMovementJoinYaw(endpoint.Yaw, mid)
		var err error
		join, err = newMovement(prev.start, endpoint, prev.speed, period)
		if err != nil {
			return err
		}
		previous = i
		if i == n-1 {
			from = endpoint
		}
		break
	}
	step, e := newMovement(from, to, speed, period)
	if e != nil {
		return e
	}
	if previous >= 0 {
		q.steps[previous] = join
	}
	q.steps = append(q.steps, step)
	return nil
}

func (q *TravelQueue) Advance(delta float64) (Figure, bool, error) {
	if math.IsNaN(delta) || math.IsInf(delta, 0) || delta < 0 {
		return Figure{}, false, errors.New("invalid retained travel delta")
	}
	if len(q.steps) == 0 {
		return Figure{}, false, nil
	}
	q.elapsed += delta
	for {
		head := &q.steps[0]
		if q.elapsed < head.duration {
			pose, _, err := head.SourceSample(float32(q.elapsed))
			return pose, err == nil, err
		}
		q.elapsed -= head.duration
		last := head.target
		q.steps = q.steps[1:]
		if len(q.steps) == 0 {
			*q = TravelQueue{}
			return last, true, nil
		}
	}
}

func (q *TravelQueue) Position(to Figure) {
	q.steps = append(q.steps, Movement{start: to, target: to, placement: true})
}

func (q *TravelQueue) fullDuration() float32 {
	var total float32
	for _, step := range q.steps {
		total += float32(step.duration)
	}
	return total
}
func (q *TravelQueue) rescale(seconds float32) {
	total := q.fullDuration()
	if total <= 0 {
		return
	}
	ratio := seconds / total
	for i := range q.steps {
		q.steps[i].duration = float64(float32(q.steps[i].duration) * ratio)
	}
}
