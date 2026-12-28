// SPDX-License-Identifier: MIT
package audio

import (
	"errors"
	"fmt"

	"bonasusx5/internal/xmlhost"
)

type soundRange [2]int32

func (r soundRange) sample(b *Clips) int32 {
	return int32(int64(r[0]) + int64(b.draw(uint32(int64(r[1])-int64(r[0])))))
}

func loopDelay(loop bool, r soundRange) (soundRange, error) {
	if r[0] < 0 || r[1] < r[0] {
		return soundRange{}, fmt.Errorf("invalid repeat delay %d..%d", r[0], r[1])
	}
	if !loop {
		return soundRange{}, nil
	}
	return r, nil
}

type preparation struct {
	listener *ListenerPose
	restart  *float32
}

func (s preparation) admit(b *Clips, delay soundRange, skip int32) (bool, error) {
	if skip < 0 || skip > 100 {
		return false, fmt.Errorf("invalid iNotPlayPercent %d", skip)
	}
	if s.restart == nil {
		return int32(b.draw(100)) >= skip, nil
	}
	if delay == (soundRange{}) || !isFiniteSpatial(*s.restart) || *s.restart < 0 {
		return false, errors.New("invalid restart for audio script")
	}
	return true, nil
}

func (s preparation) deadline(b *Clips, delay soundRange) float32 {
	if s.restart == nil {
		return 0
	}
	ms := delay.sample(b)
	return float32(float64(*s.restart) + float64(ms)*float64(float32(.001)))
}

type relativePlacement struct {
	start, end int
	distance   soundRange
}

func (b *Clips) relativePlacement(row xmlhost.Cursor, distance, velocity soundRange, pose *ListenerPose) (relativePlacement, error) {
	var p relativePlacement
	if pose == nil {
		return p, errors.New("no applied world-camera listener")
	}
	for _, v := range pose.Eye {
		if !isFiniteSpatial(v) {
			return p, errors.New("non-finite listener position")
		}
	}
	if b.positionsErr != nil {
		return p, b.positionsErr
	}
	if distance[0] < 0 || velocity != (soundRange{}) {
		return p, fmt.Errorf("unavailable listener distance %v or velocity %v", distance, velocity)
	}
	p.distance = distance
	for i, tag := range []string{"StartPosition", "EndPosition"} {
		id, err := b.positions.field(row, tag)
		if err != nil {
			return p, err
		}
		if id < 0 || id > 11 {
			return p, fmt.Errorf("unrecognized %s position ordinal %d", tag, id)
		}
		if i == 0 {
			p.start = id
		} else {
			p.end = id
		}
	}
	return p, nil
}

func (b *Clips) direction(id int) [2]float32 {
	if id == 1 {
		id = int(b.draw(10)) + 2
	}
	if id == 11 {
		id = int(b.draw(3)) + 4
	}
	return [...][2]float32{0: {}, 2: {}, 3: {0, 1}, 4: {0, -1}, 5: {-1, -1}, 6: {1, -1}, 7: {-1, 0}, 8: {1, 0}, 9: {-1, 1}, 10: {1, 1}}[id]
}

func (p relativePlacement) offset(b *Clips, eye [3]float32) (out [3]float32) {
	distance := float32(p.distance.sample(b))
	b.draw(0)
	start := b.direction(p.start)
	b.direction(p.end)
	for i, v := range start {
		absolute := float32(eye[i] + v*distance)
		out[i] = absolute - eye[i]
	}
	return out
}
