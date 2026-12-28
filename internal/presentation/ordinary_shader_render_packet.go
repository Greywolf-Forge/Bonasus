// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

func CaptureCulledOrdinaryEffectDrawForCameraWithShaderRole(
	origin *nap.CurrentImport, root int, source string, class, key int32, flag bool,
	camera WorldFrame, process *ParticleProcess, projection nap.CurrentCullProjection,
	execute func(nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error),
) (*OrdinaryEffectDraw, error) {
	if projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("ordinary shader DRAW needs a completed nonempty output")
	}
	builder, err := newOrdinaryRenderPacketCapture(origin, root, source, class, key, flag, camera, true, nil, projection)
	if err != nil {
		return nil, err
	}
	outcome, err := builder.tree.SnapshotOrdinaryShaderDrawRole(projection, execute, builder.capture,
		func() (*nap.CurrentTree, error) {
			return CloneCurrentTree(builder.tree, new(nap.InlineTimeCache), process)
		})
	if err != nil {
		return nil, err
	}
	if outcome.Snapshot == nil {
		builder.draw.Packet.tail = outcome.TailError
		return builder.draw, nil
	}
	world, err := outcome.Snapshot.World(root)
	if err != nil {
		return nil, err
	}
	return &OrdinaryEffectDraw{Identity: origin.Identity(), RenderClass: class, SourceKey: key,
		DrawFlag: flag, ModelWorld: world, View: UnitCurrentView{
			Tree: outcome.Snapshot, ShaderParameters: outcome.Parameters,
			View: builder.draw.Packet.rootView, Source: source, Cull: projection,
		}}, nil
}

func CaptureCulledOrdinaryGeneratedRenderPacketWithShaderRole(
	root nap.CurrentAVReference, identity GeneratedModelRootIdentity,
	class, key int32, flag bool, camera WorldFrame, projection nap.CurrentCullProjection,
	execute func(nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error),
) (*OrdinaryEffectDraw, error) {
	if projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("generated ordinary shader DRAW needs a completed nonempty output")
	}
	builder, err := newGeneratedOrdinaryRenderPacketCapture(root, identity, class, key, flag, camera, projection)
	if err != nil {
		return nil, err
	}
	outcome, err := builder.tree.SnapshotOrdinaryShaderDrawRole(projection, execute, builder.capture, nil)
	if err != nil {
		return nil, err
	}
	if outcome.Snapshot != nil {
		return nil, errors.New("generated ordinary shader DRAW unexpectedly returned a full snapshot")
	}
	builder.draw.Packet.tail = outcome.TailError
	return builder.draw, nil
}

func CaptureCulledProjectedCommonContourRenderPacketWithShaderRole(
	completed *nap.CurrentCompletedContourProjection,
	origin *nap.CurrentImport, root int, source string, class, key int32, flag bool,
	camera WorldFrame, projection nap.CurrentCullProjection,
	execute func(nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error),
) (*OrdinaryEffectDraw, error) {
	if completed == nil || projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("projected common shader DRAW needs its completed projection and nonempty Cull")
	}
	builder, err := newOrdinaryRenderPacketCapture(origin, root, source, class, key, flag, camera, true, nil, projection)
	if err != nil {
		return nil, err
	}
	return captureProjectedCommonContourShaderPacket(builder, completed, projection, execute)
}

func CaptureCulledProjectedCommonContourGeneratedRenderPacketWithShaderRole(
	completed *nap.CurrentCompletedContourProjection,
	root nap.CurrentAVReference, identity GeneratedModelRootIdentity,
	class, key int32, flag bool, camera WorldFrame, projection nap.CurrentCullProjection,
	execute func(nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error),
) (*OrdinaryEffectDraw, error) {
	if completed == nil || projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("projected generated shader DRAW needs its completed projection and nonempty Cull")
	}
	builder, err := newGeneratedOrdinaryRenderPacketCapture(root, identity, class, key, flag, camera, projection)
	if err != nil {
		return nil, err
	}
	return captureProjectedCommonContourShaderPacket(builder, completed, projection, execute)
}

func captureProjectedCommonContourShaderPacket(
	builder *ordinaryRenderPacketCapture, completed *nap.CurrentCompletedContourProjection,
	projection nap.CurrentCullProjection,
	execute func(nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error),
) (*OrdinaryEffectDraw, error) {
	builder.projected = completed
	outcome, err := builder.tree.SnapshotOrdinaryShaderDrawRole(projection, execute, builder.capture, nil)
	if err != nil {
		return nil, err
	}
	if outcome.Snapshot != nil {
		return nil, errors.New("projected common shader DRAW unexpectedly returned a full snapshot")
	}
	builder.draw.Packet.tail = outcome.TailError
	return builder.draw, nil
}
