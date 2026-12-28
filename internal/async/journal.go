package async

import (
	"errors"
	"sync"
)

type Journal[T any] struct {
	mu   sync.Mutex
	last uint64
	rows []T
}

func (j *Journal[T]) Post(v T) {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.rows = append(j.rows, v)
	j.last++
}

func (j *Journal[T]) Mark() uint64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.last
}

func (j *Journal[T]) TakeThrough(mark uint64) ([]T, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	consumed := j.last - uint64(len(j.rows))
	if mark < consumed || mark > j.last {
		return nil, errors.New("publication outside retained event history")
	}
	n := int(mark - consumed)
	rows := j.rows[:n:n]
	j.rows = j.rows[n:]
	if len(j.rows) == 0 {
		j.rows = nil
	}
	return rows, nil
}
