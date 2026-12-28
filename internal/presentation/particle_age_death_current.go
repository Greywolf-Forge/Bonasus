// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleAgeDeathFrame struct {
	capturedData  nap.CurrentParticleDataReference
	operand       particleDataOperand
	index         uint16
	remaining     uint32
	spawnBranch   bool
	newAge        float64
	correctedTime float32
	phase         string
	target        particleMeshRef
	spawn         particleAgeDeathPointer
}

type particleAgeDeathPrefixError struct {
	cause error
	frame *particleAgeDeathFrame
}

func (e *particleAgeDeathPrefixError) Error() string {
	return fmt.Sprintf("NiPSysAgeDeathModifier %s particle%d: %v", e.frame.phase, e.frame.index, e.cause)
}
func (e *particleAgeDeathPrefixError) Unwrap() error { return e.cause }

func (e *ParticleInstance) updateCurrentAgeDeath(record int32, capturedData nap.CurrentParticleDataReference, at float32) error {
	return e.updateParticleAgeDeath(record, particleDataOperand{physical: capturedData}, at)
}

func (e *ParticleInstance) updateParticleAgeDeath(record int32, operand particleDataOperand, at float32) (returned error) {
	frame := &particleAgeDeathFrame{capturedData: operand.physical, operand: operand, phase: "lifetime read modifier"}
	defer func() {
		if returned != nil {
			returned = &particleAgeDeathPrefixError{cause: returned, frame: frame}
		}
	}()
	entry, err := operand.ageDeath(e, record)
	if err != nil {
		return err
	}
	if entry.spawnOnDeath != 0 {
		frame.phase = "lifetime check spawn"
		frame.spawnBranch = !entry.spawn.isNull()
	}
	frame.phase = "lifetime read active count"
	if frame.spawnBranch {
		frame.phase = "lifetime read spawn count"
	}
	data, err := operand.borrow()
	if err != nil {
		return err
	}
	active := data.Active
	if active == 0 {
		return nil
	}
	frame.index = active - 1
	frame.remaining = uint32(active)
	for frame.remaining != 0 {
		frame.phase = "lifetime read descriptions"
		if frame.spawnBranch {
			frame.phase = "lifetime read spawn descriptions"
		}
		data, err = operand.borrow()
		if err != nil {
			return err
		}
		descriptions := data.Descriptions
		frame.phase = "lifetime load time"
		if frame.spawnBranch {
			frame.phase = "lifetime load spawn time"
		}
		if !finiteBirth(at) {
			return errors.New("time exceeds the finite PC24 operand contract")
		}
		frame.phase = "lifetime read last update"
		if frame.spawnBranch {
			frame.phase = "lifetime read last spawn update"
		}
		if int(frame.index) >= len(descriptions) {
			return errors.New("LastUpdate lacks reached Description storage")
		}
		last := descriptions[frame.index].LastUpdate
		if !finiteBirth(last) {
			return errors.New("LastUpdate exceeds the finite PC24 operand contract")
		}
		delta := pc24.Sub(float64(at), float64(last))
		frame.phase = "lifetime read age"
		if frame.spawnBranch {
			frame.phase = "lifetime read spawn age"
		}
		age := descriptions[frame.index].Age
		if !finiteBirth(age) {
			return errors.New("Age exceeds the finite PC24 operand contract")
		}
		frame.newAge = pc24.Add(delta, float64(age))
		var death bool
		if frame.spawnBranch {
			frame.phase = "lifetime read spawn lifespan"
			life := descriptions[frame.index].Lifespan
			if !finiteBirth(life) {
				return errors.New("Lifespan exceeds the finite FCOM operand contract")
			}
			death = frame.newAge > float64(life)
			frame.phase = "lifetime store spawn age"
			descriptions[frame.index].Age = float32(frame.newAge)
		} else {
			frame.phase = "lifetime store age"
			descriptions[frame.index].Age = float32(frame.newAge)
			frame.phase = "lifetime read lifespan"
			life := descriptions[frame.index].Lifespan
			if !finiteBirth(life) {
				return errors.New("Lifespan exceeds the finite FCOMP operand contract")
			}
			death = frame.newAge > float64(life)
		}
		if death {
			if frame.spawnBranch {
				frame.phase = "lifetime get spawn target"
				frame.target, err = e.currentModifierTarget(record)
				if err != nil {
					return err
				}
				frame.phase = "lifetime check expiration"

				life := descriptions[frame.index].Lifespan
				if !finiteBirth(life) {
					return errors.New("fresh Lifespan exceeds the finite PC24 operand contract")
				}
				sum := pc24.Add(float64(at), float64(life))
				frame.phase = "lifetime reload spawn modifier"
				current, err := operand.ageDeath(e, record)
				if err != nil {
					return err
				}
				frame.spawn = current.spawn
				frame.phase = "lifetime resolve spawn"
				if frame.spawn.isNull() {
					return errors.New("latched Spawn branch reached a NULL current vtable receiver")
				}
				frame.phase = "lifetime subtract elapsed"
				corrected := pc24.Sub(sum, frame.newAge)
				frame.phase = "lifetime set spawn time"
				frame.correctedTime = float32(corrected)
				frame.phase = "lifetime apply spawn"
				if operand.values != nil {
					return &nap.UnsupportedCurrent{Operation: "Plot AgeDeath reached Spawn without a qualified copied allocation receiver"}
				}
				if err := frame.spawn.spawnCurrent(at, frame.correctedTime, frame.index, e, frame.target, e.process, e.currentImport); err != nil {
					return err
				}
			}
			frame.phase = "lifetime remove particle"
			if frame.spawnBranch {
				frame.phase = "lifetime remove spawned particle"
			}

			data, err = operand.borrow()
			if err != nil {
				return err
			}
			if err := data.Remove(frame.index); err != nil {
				return err
			}
		}

		frame.index--
		frame.remaining--
	}
	return nil
}
