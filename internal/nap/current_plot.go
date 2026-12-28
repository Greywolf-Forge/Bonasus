// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
)

func (i *CurrentImport) PlacePlotPiece(piece *PlotPiece, placement lsystem.DefinitionTransform) (int, error) {
	root := i.root
	if piece != nil && !piece.detached && !piece.Batch {
		var err error
		root, err = i.RecordObject(piece.Object)
		if err != nil {
			return -1, err
		}
	}
	return i.placePlotPieceAt(root, piece, placement)
}

func (i *CurrentImport) placePlotPieceAt(root int, piece *PlotPiece, placement lsystem.DefinitionTransform) (int, error) {
	return i.placePlotPieceAtPhase(root, piece, placement, false, false)
}

func (i *CurrentImport) placePlotPieceAtPhase(root int, piece *PlotPiece, placement lsystem.DefinitionTransform, rootPlaced, deferMaterial bool) (int, error) {
	const pc = lsystem.DefinitionPrecision24
	id := root
	if piece != nil && (piece.detached || piece.Batch) {
		var err error
		id, err = i.RecordObject(piece.Object)
		if err != nil {
			return -1, err
		}
	}
	node := i.tree.nodes[id]
	local := node.local
	absolute := func(v float32) float32 { return math.Float32frombits(math.Float32bits(v) & 0x7fffffff) }
	if piece != nil && piece.Batch {
		var path []int
		for current := id; current >= 0; current = i.tree.nodes[current].parent {
			path = append(path, current)
			if current == root {
				break
			}
		}
		if len(path) == 0 || path[len(path)-1] != root {
			return -1, errors.New("Plot batch piece is outside its acquired root")
		}
		local = plotIdentity()
		for at := len(path) - 1; at >= 0; at-- {
			value := i.tree.nodes[path[at]].local
			var err error
			if at == len(path)-1 && !rootPlaced {
				value, err = lsystem.ComposeInstanceTransform(placement, value, pc)
				if err != nil {
					return -1, err
				}
				value.Scale = absolute(value.Scale)
			}
			local, err = lsystem.ComposeInstanceTransform(local, value, pc)
			if err != nil {
				return -1, err
			}
		}
		local.Scale = absolute(local.Scale)
	} else {
		if piece != nil && piece.detached {
			for parent := node.parent; parent >= 0; parent = i.tree.nodes[parent].parent {
				var err error
				local, err = lsystem.ComposeInstanceTransform(i.tree.nodes[parent].local, local, pc)
				if err != nil {
					return -1, err
				}
				local.Scale = absolute(local.Scale)
				if parent == root {
					break
				}
			}
		}
		var err error
		local, err = lsystem.ComposeInstanceTransform(placement, local, pc)
		if err != nil {
			return -1, err
		}
		local.Scale = absolute(local.Scale)
	}
	if !deferMaterial {
		if err := i.applyPlotPieceMaterial(id, piece); err != nil {
			return -1, err
		}
	}
	node.local = local
	return id, nil
}

func (i *CurrentImport) applyPlotPieceMaterial(id int, piece *PlotPiece) error {
	if piece == nil || !piece.detached {
		return nil
	}
	node := i.tree.nodes[id]
	if node.shape == nil {
		return errors.New("detached Plot piece is not a geometry")
	}
	shape := piece.Material(node.currentShape())
	node.shape = &shape
	if piece.batchName != "" {
		return i.tree.SetName(id, piece.batchName)
	}
	return nil
}

func (s *CurrentTree) NewGeometry(shape RestShape) (int, error) {
	return s.newCurrentGeneratedGeometry(shape)
}

func (s *PlotMetadata) AttachPlot(parent, child int, force *string) (int, string, error) {
	return s.AttachPlotWithContourInitializer(parent, child, force, nil)
}

func (s *PlotMetadata) AttachPlotWithContourInitializer(parent, child int, force *string, initialize func(CurrentContourRecordInitialization) error) (int, string, error) {
	if err := s.CurrentTree.Attach(parent, child, false); err != nil {
		return child, "", err
	}
	node := s.nodes[child]
	if force != nil && node.namePresent && node.record != nil && avASCIIName(node.record.Name) == avASCIIName(*force) {
		return s.replaceGeometryWith(child, false, currentMetadataWalk{
			initializeContourRecord: currentPlotContourInitializer(initialize),
		})
	}

	if props := node.unitProperties; props != nil && props.physical && !props.prepared {
		if err := s.PrepareUnitProperties(child); err != nil {
			return child, "", err
		}
	}
	return child, "", nil
}
