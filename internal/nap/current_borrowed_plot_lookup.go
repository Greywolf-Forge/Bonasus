// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) FindPlotObject(name string) (CurrentAVReference, error) {
	state, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return CurrentAVReference{}, err
	}
	if state.terminal {
		return CurrentAVReference{}, unsupportedCurrent("borrowed name lookup reached a terminal CURRENT AV")
	}
	tree, root, err := r.Resolve()
	if err != nil {
		return CurrentAVReference{}, err
	}
	object := tree.findPlotObject(root, name)
	if object < 0 {
		return CurrentAVReference{}, nil
	}
	result := CurrentAVReference{node: tree.nodes[object]}
	if err := result.live(); err != nil {
		return CurrentAVReference{}, err
	}
	return result, nil
}
