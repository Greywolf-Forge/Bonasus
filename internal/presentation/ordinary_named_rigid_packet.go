// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

func CaptureCulledOrdinaryNamedRigidRenderPacket(
	origin *nap.CurrentImport, root int, source string, class, key int32, flag bool,
	camera WorldFrame, projection nap.CurrentCullProjection,
	execute func(nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error),
	globals func() (*nap.CurrentShaderGlobalObservation, error),
) (*OrdinaryEffectDraw, error) {
	if err := ordinaryRenderPacketOrigin(origin, root); err != nil {
		return nil, err
	}
	if projection.IsZero() || projection.Len() == 0 {
		return nil, errors.New("named ordinary cull packet needs a completed nonempty output")
	}
	view, err := ordinaryCullPacketView(origin, root, source, camera, projection)
	if err != nil {
		return nil, err
	}
	tree := origin.Tree()
	world, err := tree.World(root)
	if err != nil {
		return nil, err
	}
	if execute == nil || globals == nil {
		return nil, errors.New("named ordinary cull packet requires its actual shader and GLOBAL receivers")
	}
	packet := &OrdinaryRenderPacket{identity: origin.Identity(), rootView: view, source: source, camera: camera, cull: projection}
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	bank, err := tree.SnapshotNamedRigidShaderDrawRole(root, execute,
		func() ([]*nap.CurrentNamedRigidDrawObservation, *nap.CurrentShaderGlobalObservation, error) {
			var rows []*nap.CurrentNamedRigidDrawObservation
			for index := 0; index < projection.Len(); index++ {
				item, rowErr := projection.Row(index)
				if rowErr != nil {
					packet.tail = rowErr
					break
				}
				row, rowErr := tree.CaptureCurrentNamedRigidDraw(item, eye, basis)
				if rowErr != nil {
					packet.tail, packet.failedItem, packet.hasFailedItem = rowErr, item, true
					break
				}
				rows = append(rows, row)
				packet.rows = append(packet.rows, ordinaryRenderRow{namedRigid: row})
			}

			values, err := globals()
			return rows, values, err
		})
	if err != nil {
		return nil, err
	}
	if bank == nil {
		return nil, errors.New("named ordinary cull packet lost its completed row seal")
	}
	if err := tree.CompleteCullPacket(projection); err != nil {
		return nil, err
	}
	return &OrdinaryEffectDraw{Identity: origin.Identity(), RenderClass: class, SourceKey: key,
		DrawFlag: flag, ModelWorld: world, Packet: packet}, nil
}

func ordinaryCullPacketView(origin *nap.CurrentImport, root int, source string, camera WorldFrame, projection nap.CurrentCullProjection) (nap.CurrentView, error) {
	if err := projection.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
		return nap.CurrentView{}, err
	}
	identity, identityErr := projection.ImportIdentity()
	first, rowErr := projection.Row(0)
	if identityErr != nil || rowErr != nil || identity != origin.Identity() || first.View.Root != root || first.Source != source {
		return nap.CurrentView{}, errors.New("ordinary cull packet lost its actual import/root/source")
	}
	return first.View, nil
}
