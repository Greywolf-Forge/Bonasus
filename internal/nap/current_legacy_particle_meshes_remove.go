// SPDX-License-Identifier: MIT
package nap

func (d *CurrentGeometryData) removeLegacyParticleMeshData(index uint16) error {
	m, f, err := d.meshCall("remove", index)
	if err != nil {
		return err
	}
	last := d.legacyParticles.active - 1
	node, err := m.physicalNode()
	if err != nil {
		return err
	}
	f.phase = "last-node-v80"
	if index == last {
		f.output, err = detachCurrentPlainNodeChildAt(node, last)
		if err != nil {
			return err
		}
		f.phase = "last-output-release"
		if !f.output.IsNull() {
			if err := f.output.Release(); err != nil {
				return err
			}
		}
		f.output = CurrentAVReference{}
	} else {
		f.lastOutput, err = detachCurrentPlainNodeChildAt(node, last)
		if err != nil {
			return err
		}
		f.phase = "index-node"
		node, err = m.physicalNode()
		if err != nil {
			return err
		}
		f.phase = "index-node-v80"
		f.output, err = detachCurrentPlainNodeChildAt(node, index)
		if err != nil {
			return err
		}
		f.phase = "index-output-release"
		if !f.output.IsNull() {
			if err := f.output.Release(); err != nil {
				return err
			}
		}
		f.output = CurrentAVReference{}

		f.phase = "replacement-node"
		node, err = m.physicalNode()
		if err != nil {
			return err
		}
		f.phase = "replacement-node-v84"
		f.output, err = (CurrentAVReference{node: node}).SetChildAt(index, f.lastOutput)
		if err != nil {
			return err
		}
		f.phase = "replacement-output-release"
		if !f.output.IsNull() {
			if err := f.output.Release(); err != nil {
				return err
			}
		}
		f.output = CurrentAVReference{}
		f.phase = "last-output-release"
		if !f.lastOutput.IsNull() {
			if err := f.lastOutput.Release(); err != nil {
				return err
			}
		}
		f.lastOutput = CurrentAVReference{}
	}
	f.phase = "remove base particle"

	if err := d.removeLegacyParticleDataBase(index); err != nil {
		return err
	}
	m.call = nil
	return nil
}
