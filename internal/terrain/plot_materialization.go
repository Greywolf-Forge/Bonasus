// SPDX-License-Identifier: MIT
package terrain

type PlotMaterializationKind uint8

const (
	PlotMaterializationCompleted PlotMaterializationKind = iota
	PlotMaterializationEmptyReset
)

type PlotMaterializationRequest struct {
	Incarnation uint32
	Kind        PlotMaterializationKind
	Body        PlotBody
}
