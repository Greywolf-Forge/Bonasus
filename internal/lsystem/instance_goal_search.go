package lsystem

import "fmt"

type InstanceGoal struct {
	Definition int
	Payload    [3]uint32
}

type InstanceGoalPolicy struct {
	InstancePriority   InstanceScoreFunc
	ProductionPriority func(*Instance, int, InstanceGoal) (float32, error)
	Explore            func(*Instance, InstanceGoal) (bool, error)
	ApplyProduction    func(*Instance, int, InstanceGoal) (bool, error)
	Finalize           func(*Instance, InstanceGoal) (bool, error)
}

func (o *InstanceOwner) SearchGoal(goal InstanceGoal, policy InstanceGoalPolicy) (bool, error) {
	if o.failure != nil {
		return false, o.failure
	}
	if goal.Definition < 0 || goal.Definition >= len(o.definition.Bindings.Nodes) || policy.InstancePriority == nil || policy.ProductionPriority == nil || policy.Explore == nil || policy.ApplyProduction == nil || policy.Finalize == nil {
		return false, o.fail(fmt.Errorf("complete admitted goal search policy/definition/bound required"))
	}
	nodes, err := rankGoalSearchInstances(o.Frontier())
	if err != nil {
		return false, o.fail(err)
	}
	var visit func(*Instance) (bool, error)
	visit = func(i *Instance) (bool, error) {
		if err := o.admit(i); err != nil {
			return false, err
		}
		if i.Definition == goal.Definition {
			pass, err := policy.Finalize(i, goal)
			if err != nil {
				return false, o.fail(err)
			}
			if pass {
				i.Application = [4]uint32{uint32(goal.Definition) + 1, goal.Payload[0], goal.Payload[1], goal.Payload[2]}
				i.Applied = true
				i.Excluded = true
			}
			return pass, nil
		}
		adjacency := o.definition.Bindings.Nodes[i.Definition].Productions
		if len(adjacency) == 0 {
			return false, nil
		}
		pass, err := policy.Explore(i, goal)
		if err != nil {
			return false, o.fail(err)
		}
		if !pass {
			return false, nil
		}
		scores := make([]float32, len(adjacency))
		for ordinal, production := range adjacency {
			scores[ordinal], err = policy.ProductionPriority(i, production, goal)
			if err != nil {
				return false, o.fail(err)
			}
		}
		order, err := RankProductionCandidates(scores)
		if err != nil {
			return false, o.fail(err)
		}
		for _, ordinal := range order {
			production := adjacency[ordinal]
			if err = o.Expand(i, ordinal, policy.InstancePriority); err != nil {
				return false, err
			}
			pass, err = policy.ApplyProduction(i, production, goal)
			if err != nil {
				return false, o.fail(err)
			}
			if pass {
				children, err := rankGoalSearchInstances(i.Children)
				if err != nil {
					return false, o.fail(err)
				}
				for _, child := range children {
					found, err := visit(child)
					if err != nil || found {
						return found, err
					}
				}
			}
			if err = o.Collapse(i); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	for _, i := range nodes {
		if i.Excluded {
			continue
		}
		pass, err := policy.Explore(i, goal)
		if err != nil {
			return false, o.fail(err)
		}
		if !pass {
			continue
		}
		found, err := visit(i)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func rankGoalSearchInstances(input []*Instance) ([]*Instance, error) {
	keys := make([]float32, len(input))
	for i, node := range input {
		if node == nil {
			return nil, fmt.Errorf("nil goal search instance")
		}
		keys[i] = node.Priority.Value()
	}

	order, err := RankCityGoalCandidates(keys)
	if err != nil {
		return nil, err
	}
	out := make([]*Instance, len(order))
	for i, j := range order {
		out[i] = input[j]
	}
	return out, nil
}
