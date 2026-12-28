// SPDX-License-Identifier: MIT
package nap

import "math"

type CurrentNormalTableVisitor func(visit func(*[256]uint32) error) error

func (i *CurrentImport) SetNormalTableVisitor(visit CurrentNormalTableVisitor) {
	i.normalTableVisitor = visit
}

func (p *EffectIssuer) SetNormalTable(visit CurrentNormalTableVisitor) {
	p.normalTable.Store(&visit)
}

func (i *CurrentImport) normalTable() CurrentNormalTableVisitor {
	if i.normalTableVisitor != nil || i.tree == nil || i.tree.effects == nil {
		return i.normalTableVisitor
	}
	if visit := i.tree.effects.normalTable.Load(); visit != nil {
		return *visit
	}
	return nil
}

type currentMorphNormalizer func([3]float32, float32) ([3]float32, error)

func currentMorphTableNormalizer(table *[256]uint32) currentMorphNormalizer {
	return func(v [3]float32, squared float32) ([3]float32, error) {
		if math.Float32bits(squared) != 0 && table == nil {
			return [3]float32{}, unsupportedCurrent("normal operation requires its physical process normalization table")
		}
		return currentNormalizeApproxSquared(v, squared, table), nil
	}
}

func currentMorphVisitedNormalizer(visit CurrentNormalTableVisitor) currentMorphNormalizer {
	return func(v [3]float32, squared float32) ([3]float32, error) {
		if math.Float32bits(squared) == 0 {
			return currentNormalizeApproxSquared(v, squared, nil), nil
		}
		if visit == nil {
			return [3]float32{}, unsupportedCurrent("normal operation lacks its physical process table visitor")
		}
		var out [3]float32
		called := false
		err := visit(func(table *[256]uint32) error {
			if called {
				return unsupportedCurrent("normal table visitor invoked the operation twice")
			}
			called = true
			if table == nil {
				return unsupportedCurrent("normal table visitor supplied no physical table")
			}
			out = currentNormalizeApproxSquared(v, squared, table)
			return nil
		})
		if err != nil {
			return [3]float32{}, err
		}
		if !called {
			return [3]float32{}, unsupportedCurrent("normal table visitor did not reach its operation")
		}
		return out, nil
	}
}
