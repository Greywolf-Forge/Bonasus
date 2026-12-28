package lsystem

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

func RankProductionCandidates(scores []float32) ([]int, error) {
	if len(scores) > math.MaxInt32 {
		return nil, fmt.Errorf("unadmitted production count")
	}
	indices := make([]int, len(scores))
	for i, value := range scores {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return nil, fmt.Errorf("nonfinite production priority")
		}
		indices[i] = i
	}
	slices.SortFunc(indices, func(a, b int) int {
		if scores[a] < scores[b] {
			return -1
		}
		if scores[b] < scores[a] {
			return 1
		}
		return cmp.Compare(a, b)
	})
	return indices, nil
}

type InstanceExecutionPolicy struct {
	InstancePriority   InstanceScoreFunc
	ProductionPriority func(*Instance, int) (float32, error)
	AllowsProduction   func(*Instance, int) (bool, error)
	ApplyProduction    func(*Instance, int) (bool, error)
	Finalize           func(*Instance) (bool, error)
	Stop               func(*InstanceOwner) (bool, error)
}

func (o *InstanceOwner) Execute(policy InstanceExecutionPolicy) error {
	if o.failure != nil {
		return o.failure
	}
	if policy.InstancePriority == nil || policy.ProductionPriority == nil || policy.AllowsProduction == nil || policy.ApplyProduction == nil || policy.Finalize == nil || policy.Stop == nil {
		return o.fail(fmt.Errorf("complete explicit instance execution policy/bound required"))
	}
	queue, err := o.PrepareQueue(policy.InstancePriority)
	if err != nil {
		return err
	}
	for {
		stop, err := policy.Stop(o)
		if err != nil {
			return o.fail(err)
		}
		if stop || queue.Len() == 0 {
			return o.SetFrontierEnabled(true)
		}
		i, _ := queue.Pop()
		adjacency := o.definition.Bindings.Nodes[i.Definition].Productions
		if len(adjacency) == 0 {
			finalized, err := policy.Finalize(i)
			if err != nil {
				return o.fail(err)
			}
			if finalized {
				i.Excluded = true
			}
			continue
		}
		scores := make([]float32, len(adjacency))
		for ordinal, production := range adjacency {
			value, err := policy.ProductionPriority(i, production)
			if err != nil {
				return o.fail(err)
			}
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return o.fail(fmt.Errorf("nonfinite production priority"))
			}
			scores[ordinal] = value
		}
		order, err := RankProductionCandidates(scores)
		if err != nil {
			return o.fail(err)
		}
		for _, ordinal := range order {
			production := adjacency[ordinal]
			allowed, err := policy.AllowsProduction(i, production)
			if err != nil {
				return o.fail(err)
			}
			if !allowed {
				continue
			}
			if err := o.Expand(i, ordinal, policy.InstancePriority); err != nil {
				return err
			}
			accepted, err := policy.ApplyProduction(i, production)
			if err != nil {
				return o.fail(err)
			}
			if !accepted {
				if err := o.Collapse(i); err != nil {
					return err
				}
				continue
			}
			for _, child := range i.Children {

				if err := queue.heap.Push(&child.Priority); err != nil {
					return o.fail(err)
				}
				queue.instances[&child.Priority] = child
			}
			break
		}
	}
}
