//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

type WaterNoDrawReport struct {
	DesignatedInstances                       int
	Incarnation                               uint32
	Ordinal, DrawBegun                        uint64
	TargetSide                                uint32
	Window                                    SourceWindowRID
	Token, RecordingSerial, CommandFrame      int64
	ConsumerViewport                          SourceViewportRID
	ConsumerRenderTarget                      SourceRenderTargetRID
	Camera, Scenario, RasterFrame, RenderPass uint64
	VisibleLayers                             uint32
	Instances                                 []WaterCulledInstance
}

type WaterCulledInstance struct {
	Instance, ObjectID uint64
	Reason             string
}

func (l *Land) waterNoDrawReport() *WaterNoDrawReport {
	f, r := l.completedWaterRecording()
	if r == nil || r.witness.material != 0 || r.geometry.noDraw == nil {
		return nil
	}
	proof, frame := r.geometry.noDraw, r.roles[0].frame
	if frame == nil || frame != r.roles[1].frame || !frame.normalEnclosing ||
		!frame.normalEndCheckCalled || !frame.endStored || frame.endSlot == nil ||
		frame.endValue != sourceRendererWaitingForDisplay || !frame.last.known ||
		!frame.last.closed || !frame.last.endCompleted || frame.token != proof.Token ||
		frame.last.token != proof.Token || frame.last.rd.recordingSerial != proof.RecordingSerial {
		return nil
	}
	out := &WaterNoDrawReport{
		DesignatedInstances: len(r.regions),
		Incarnation:         f.frame.Incarnation, Ordinal: f.frame.Ordinal, DrawBegun: l.window.drawFrame.Begun,
		TargetSide: f.source.Plan.TargetSide, Window: proof.Window, Token: proof.Token,
		RecordingSerial: proof.RecordingSerial, CommandFrame: proof.CommandFrame,
		ConsumerViewport: proof.ConsumerViewport, ConsumerRenderTarget: proof.ConsumerRenderTarget,
		Camera: proof.Camera, Scenario: proof.Scenario, RasterFrame: proof.RasterFrame,
		RenderPass: proof.RenderPass, VisibleLayers: proof.VisibleLayers,
	}
	for _, row := range proof.Instances {
		out.Instances = append(out.Instances, WaterCulledInstance{
			Instance: row.Instance, ObjectID: row.ObjectID, Reason: row.Reason,
		})
	}
	return out
}
