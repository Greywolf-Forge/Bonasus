// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/formation"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type unitSubCommandKind uint8

const (
	unitWarmup unitSubCommandKind = iota
	unitTemporaryHide
	unitPosition
	unitDelay
	unitMovement
	unitAnimationPath
	unitAnimationMode
	unitCameraCommand
	unitFlag
	unitParallel
	unitSequence
)

type unitSubGroup struct {
	members []*unitSubCommand
	elapsed float32
	next    int
}

type unitSubCommand struct {
	group     *unitSubGroup
	flag      uint32
	enable    bool
	released  bool
	kind      unitSubCommandKind
	duration  float32
	path      int32
	mode      int32
	remaining float32
	hidden    bool
	position  formation.Figure
	movement  formation.Movement
}

func predictUnitSub(local lsystem.DefinitionTransform, group int, queue []*unitSubCommand) formation.Figure {
	return formation.Figure{MeshGroup: group, Point: predictUnitSubPoint(local, queue), Yaw: predictUnitSubYaw(local, queue)}
}
func predictUnitSubPoint(local lsystem.DefinitionTransform, queue []*unitSubCommand) [3]float32 {
	return predictCommandPoint(local.Translation, queue)
}
func predictCommandPoint(point [3]float32, queue []*unitSubCommand) [3]float32 {
	for _, command := range queue {
		switch command.kind {
		case unitPosition:
			point = command.position.Point
		case unitMovement:
			point = command.movement.SourceTarget().Point
		case unitSequence, unitParallel:
			point = predictCommandPoint(point, command.group.members)
		}
	}
	return point
}
func predictUnitSubYaw(local lsystem.DefinitionTransform, queue []*unitSubCommand) float32 {
	return predictCommandYaw(pc24.Atan2(local.Rotation[3], local.Rotation[0]), queue)
}
func predictCommandYaw(yaw float32, queue []*unitSubCommand) float32 {
	for _, command := range queue {
		switch command.kind {
		case unitPosition:
			yaw = command.position.Yaw
		case unitMovement:
			yaw = command.movement.SourceTarget().Yaw
		case unitSequence, unitParallel:
			yaw = predictCommandYaw(yaw, command.group.members)
		}
	}
	return yaw
}
