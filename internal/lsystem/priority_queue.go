package lsystem

import (
	"fmt"
	"math"
)

type InstancePriority struct{ value float32 }

func (i *InstancePriority) Value() float32 { return i.value }

func (i *InstancePriority) Set(value float32) error {
	if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
		return fmt.Errorf("nonfinite instance priority")
	}
	i.value = value
	return nil
}

type PriorityQueue struct{ entries []*InstancePriority }

func (q *PriorityQueue) Len() int { return len(q.entries) }

func (q *PriorityQueue) Push(instance *InstancePriority) error {
	if instance == nil {
		return fmt.Errorf("nil priority instance")
	}
	q.entries = append(q.entries, instance)
	q.pushUp(len(q.entries)-1, instance)
	return nil
}

func (q *PriorityQueue) pushUp(hole int, instance *InstancePriority) {
	for hole > 0 {
		parent := (hole - 1) / 2
		if !(q.entries[parent].value < instance.value) {
			break
		}
		q.entries[hole] = q.entries[parent]
		hole = parent
	}
	q.entries[hole] = instance
}

func (q *PriorityQueue) Pop() (*InstancePriority, bool) {
	if len(q.entries) == 0 {
		return nil, false
	}
	out := q.entries[0]
	last := len(q.entries) - 1
	replacement := q.entries[last]
	q.entries[last] = nil
	q.entries = q.entries[:last]
	if last == 0 {
		return out, true
	}
	hole := 0
	right := 2
	for right < last {
		child := right
		if q.entries[right].value < q.entries[right-1].value {
			child--
		}
		q.entries[hole] = q.entries[child]
		hole = child
		right = 2*hole + 2
	}
	if right == last {
		q.entries[hole] = q.entries[last-1]
		hole = last - 1
	}
	q.pushUp(hole, replacement)
	return out, true
}
