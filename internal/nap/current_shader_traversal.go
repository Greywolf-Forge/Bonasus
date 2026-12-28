// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (a *CurrentAssets) ApplyCurrentShader(root CurrentAVReference, name string, implementation uint32) (bool, error) {
	if root.IsNull() {
		return true, nil
	}
	if a == nil || a.issuer == nil {
		return false, unsupportedCurrent("shader traversal requires its physical process owner")
	}
	tree, object, err := root.Resolve()
	if err != nil {
		return false, fmt.Errorf("CURRENT shader traversal root: %w", err)
	}
	if tree.effects != a.issuer {
		return false, unsupportedCurrent("shader traversal has a foreign process namespace")
	}
	factory := a.shaderFactory
	if factory != nil && factory.assignment != nil {
		return false, unsupportedCurrent("shader traversal must finish its pending Geometry assignment before a new traversal")
	}

	all := true
	err = tree.walkUnitAV(object, func(id int, node *plotCurrentAV) error {

		if node.record == nil || node.replaced || node.effectSnapshot ||
			node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired {
			return unsupportedCurrent("shader traversal requires a live physical AV at %d", id)
		}
		if currentAVNamespace(node) != tree {
			return unsupportedCurrent("shader traversal AV %d has a foreign physical namespace", id)
		}
		if node.geometry != nil {
			if node.geometry.issuer != a.issuer ||
				node.geometry.assets != nil && node.geometry.assets != a {
				return unsupportedCurrent("shader traversal Geometry %d has a foreign process owner", id)
			}
			if node.childStorageKnown || len(node.children) != 0 {
				return unsupportedCurrent("shader traversal Geometry %d has an unqualified child array", id)
			}

			if factory == nil {
				all = false
				return nil
			}
			if !isShaderGeometry(node.record) {
				return unsupportedCurrent("shader traversal has no qualified %s assignment receiver", node.record.Type)
			}
			assigned, err := factory.assign(tree, id, name, implementation)
			if err != nil {
				if frame := factory.assignment; frame != nil &&
					frame.tree == tree && frame.node == node &&
					frame.name == shaderCString(name) && frame.request == implementation {
					return &CurrentShaderTraversalCleanupError{cause: err, factory: factory, frame: frame}
				}
				return err
			}

			all = all && assigned
			return nil
		}

		if node.record.Type == "NiCamera" {
			if node.camera == nil || node.childStorageKnown || len(node.children) != 0 {
				return unsupportedCurrent("shader traversal camera lacks its physical constructor")
			}
			return nil
		}
		if _, ok := dynamicEffectKind(node.record.Type); ok {
			if node.effectIdentity.issuer != a.issuer || node.effectIdentity.index < 2 ||
				node.childStorageKnown || len(node.children) != 0 {
				return unsupportedCurrent("shader traversal effect lacks its physical constructor")
			}
			return nil
		}
		isNode, err := currentSourceNiNode(node.record)
		if err != nil {
			return err
		}
		if !isNode {
			return unsupportedCurrent("shader traversal has no qualified %s AV receiver", node.record.Type)
		}
		if !node.childStorageKnown || len(node.children) > int(node.childCapacity) ||
			cap(node.children) < int(node.childCapacity) {
			return unsupportedCurrent("shader traversal Node lacks its actual WORD child array")
		}

		return nil
	})
	if err != nil {
		return false, err
	}
	return all, nil
}

type CurrentShaderTraversalCleanupError struct {
	cause   error
	factory *currentShaderFactory
	frame   *currentShaderAssignment
	done    bool
}

func (e *CurrentShaderTraversalCleanupError) Error() string {
	if e == nil || e.cause == nil {
		return "CURRENT shader traversal temporary cleanup pending"
	}
	return fmt.Sprintf("CURRENT shader traversal temporary cleanup pending: %v", e.cause)
}

func (e *CurrentShaderTraversalCleanupError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *CurrentShaderTraversalCleanupError) FinishCleanup() error {
	if e == nil || e.done || e.factory == nil || e.frame == nil {
		return nil
	}
	if e.factory.assignment == nil {
		e.done = true
		return nil
	}
	if e.factory.assignment != e.frame {
		return unsupportedCurrent("shader traversal cleanup lost its exact pending assignment")
	}
	if err := e.factory.finishGeometryAssignment(); err != nil {
		return err
	}
	e.done = true
	return nil
}
