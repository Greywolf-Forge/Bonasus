// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

func (p *UnitFramePublication) PacketGeometry() map[nap.CurrentGeometryDrawBorrow]struct{} {
	gates := make(map[nap.CurrentGeometryDrawBorrow]struct{})
	for i := range p.Draws {
		d := &p.Draws[i]
		switch {
		case d.Flag != nil:
			if packet := d.Flag.Packet; packet != nil {
				packet.indexGeometry(gates)
			}
		case d.Effect != nil:
			if packet := d.Effect.Packet; packet != nil {
				packet.indexGeometry(gates)
			} else if tree := d.Effect.View.Tree; tree != nil {
				tree.IndexDrawGeometry(gates)
			}
		case d.Parent != nil:
			if packet := d.Parent.Packet; packet != nil && packet.observation != nil {
				gates[packet.observation.GeometryBorrow()] = struct{}{}
			} else if tree := d.Parent.Tree; tree != nil {
				tree.IndexDrawGeometry(gates)
			}
		default:
			for j := range d.Member.Views {
				view := &d.Member.Views[j]
				if view.Packet != nil {
					view.Packet.indexGeometry(gates)
				} else if g := view.Generated; g != nil && g.Packet != nil && g.Packet.observation != nil {
					gates[g.Packet.observation.GeometryBorrow()] = struct{}{}
				}
			}
		}
	}
	delete(gates, nap.CurrentGeometryDrawBorrow{})
	return gates
}

func (p *currentRenderRows) indexGeometry(gates map[nap.CurrentGeometryDrawBorrow]struct{}) {
	for i := range p.rows {
		r := &p.rows[i]
		switch {
		case r.rigid != nil:
			gates[r.rigid.GeometryBorrow()] = struct{}{}
		case r.skinCPU != nil:
			gates[r.skinCPU.GeometryBorrow()] = struct{}{}
		case r.namedSkin != nil:
			gates[r.namedSkin.GeometryBorrow()] = struct{}{}
		case r.namedRigid != nil:
			gates[r.namedRigid.GeometryBorrow()] = struct{}{}
		case r.legacyParticle != nil:
			gates[r.legacyParticle.GeometryBorrow()] = struct{}{}
		case r.particle != nil:
			gates[r.particle.GeometryBorrow()] = struct{}{}
		case r.generated != nil:
			gates[r.generated.GeometryBorrow()] = struct{}{}
		}
	}
}
