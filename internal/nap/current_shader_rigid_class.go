// SPDX-License-Identifier: MIT
package nap

func (e CurrentGeometryTextureExecution) ClassifyCurrentRigidDraw() (CurrentRigidDrawClass, error) {
	if err := e.check(); err != nil {
		return 0, err
	}
	role := e.state.role
	return role.tree.ClassifyCurrentRigidDraw(role.item)
}
