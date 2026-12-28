// SPDX-License-Identifier: MIT
package nap

type currentShaderRoleCapture struct {
	root    int
	active  bool
	clones  int
	rows    map[*currentDrawObservation]currentShaderRowAssociation
	globals *CurrentShaderGlobalObservation
}

type currentShaderRowAssociation struct {
	occurrence CurrentDrawObject
	importID   CurrentImportIdentity
	geometry   CurrentGeometryDrawBorrow
	scopeErr   error
}

func (c *currentShaderRoleCapture) close() {
	c.active = false
	if c.globals != nil {
		c.globals.capture = nil
	}
	c.rows, c.globals = nil, nil
}

func (s *CurrentTree) captureShaderRoleRow(row *currentDrawObservation) {
	proof := s.plotCloneRequest
	if proof == nil || proof.capture == nil || !proof.capture.active {
		return
	}
	c := proof.capture
	item := row.occurrence
	association := currentShaderRowAssociation{
		occurrence: item, importID: row.importID, geometry: row.geometry,
	}
	if !item.cull.IsZero() {
		association.scopeErr = item.cull.validateItem(s, item)
	}
	if item.View.Root != c.root || !s.valid(item.Object) || item.cull.IsZero() && !s.VisibleFrom(c.root, item.Object) ||
		item.View.Import < 0 || item.View.Import >= len(s.imports) ||
		s.nodes[item.Object].currentDrawImport() != s.imports[item.View.Import] {
		association.scopeErr = unsupportedCurrent("parameter observation has a foreign draw occurrence or namespace")
	}
	if c.rows == nil {
		c.rows = make(map[*currentDrawObservation]currentShaderRowAssociation)
	}
	c.rows[row] = association
}

func (c *currentShaderRoleCapture) seal(
	entries map[currentShaderParameterKey]currentShaderParameterEntry,
	rows []*currentDrawObservation, globals *CurrentShaderGlobalObservation,
) (*CurrentShaderParameterObservation, error) {
	if !c.active || c.clones != 0 {
		return nil, unsupportedCurrent("shader role projection requires its active capture without CURRENT Clone")
	}
	if globals == nil || globals != c.globals || globals.capture != c || !globals.sealed || globals.role != nil {
		return nil, unsupportedCurrent("shader role projection requires its actual completed GLOBAL observation")
	}
	if len(rows) != len(c.rows) {
		return nil, unsupportedCurrent("shader role projection did not return its exact captured rows")
	}
	seen := make(map[*currentDrawObservation]bool, len(rows))
	for _, row := range rows {
		if _, present := c.rows[row]; !present || row == nil || row.parameters != nil || seen[row] {
			return nil, unsupportedCurrent("shader role projection returned a foreign, copied or duplicate row")
		}
		seen[row] = true
	}
	out := &CurrentShaderParameterObservation{
		root: c.root, entries: entries, rows: c.rows, globals: globals, sealed: true,
	}
	globals.projection = out
	for _, row := range rows {
		row.parameters = out
	}
	return out, nil
}

func (row *currentDrawObservation) shaderRoleObservation() (*CurrentShaderParameterObservation, error) {
	if row == nil || row.parameters == nil || !row.parameters.sealed || row.parameters.role != nil {
		return nil, unsupportedCurrent("parameter observation is absent or belongs to another CURRENT role")
	}
	out := row.parameters
	association, present := out.rows[row]
	if !present || association.occurrence != row.occurrence ||
		association.importID != row.importID || association.geometry != row.geometry {
		return nil, unsupportedCurrent("parameter observation has a foreign draw occurrence or namespace")
	}
	if association.scopeErr != nil {
		return nil, association.scopeErr
	}
	return out, nil
}

func (row *currentDrawObservation) shaderParameterEntry(index int) (currentShaderParameterEntry, error) {
	observation, err := row.shaderRoleObservation()
	if err != nil {
		return currentShaderParameterEntry{}, err
	}
	item := row.occurrence
	entry, present := observation.entries[currentShaderParameterKey{view: item.View, object: item.Object, parameter: index, cull: item.cull}]
	if !present {
		return currentShaderParameterEntry{}, unsupportedCurrent("parameter descriptor was not captured for this draw occurrence")
	}
	if entry.geometry != row.geometry {
		return currentShaderParameterEntry{}, unsupportedCurrent("parameter observation has a foreign Geometry constructor")
	}
	return entry, nil
}

func (row *CurrentNamedSkinDrawObservation) ShaderParameterSnapshot(technique *CurrentShaderTechnique, index int) (CurrentShaderParameterSnapshot, error) {
	entry, err := row.shaderRoleRow().shaderParameterEntry(index)
	if err != nil {
		return CurrentShaderParameterSnapshot{}, err
	}
	selection, selected, err := row.GeometryShaderSelection()
	if err != nil {
		return CurrentShaderParameterSnapshot{}, err
	}
	return entry.snapshot(selection, selected, technique)
}

func (row *currentDrawObservation) applyObservedGlobalVector(technique *CurrentShaderTechnique, index int) error {
	name, err := technique.globalVectorParameter(index)
	if err != nil {
		return err
	}
	observation, err := row.shaderRoleObservation()
	if err != nil {
		return err
	}
	globals := observation.globals
	if globals == nil || !globals.sealed || globals.role != nil || globals.projection != observation {
		return unsupportedCurrent("GLOBAL observation is absent or belongs to another CURRENT role")
	}
	entry, err := globals.observedValue(technique, name)
	if err != nil {
		return err
	}
	vector, err := entry.vector()
	if err != nil {
		return err
	}
	return technique.SetVector(index, vector)
}

func (row *currentDrawObservation) applyObservedGlobalMatrix(technique *CurrentShaderTechnique, index int) error {
	parameter, err := technique.globalMatrixParameter(index)
	if err != nil {
		return err
	}
	observation, err := row.shaderRoleObservation()
	if err != nil {
		return err
	}
	globals := observation.globals
	if globals == nil || !globals.sealed || globals.role != nil || globals.projection != observation {
		return unsupportedCurrent("GLOBAL observation is absent or belongs to another CURRENT role")
	}
	entry, err := globals.observedValue(technique, shaderCString(parameter.Name))
	if err != nil {
		return err
	}
	matrix, err := entry.matrixFor(technique.effect.Types[parameter.TypeID])
	if err != nil {
		return err
	}
	return technique.SetMatrix(index, matrix)
}

func (row *CurrentNamedSkinDrawObservation) ApplyObservedGlobalVector(technique *CurrentShaderTechnique, index int) error {
	return row.shaderRoleRow().applyObservedGlobalVector(technique, index)
}
func (row *CurrentNamedSkinDrawObservation) ApplyObservedGlobalMatrix(technique *CurrentShaderTechnique, index int) error {
	return row.shaderRoleRow().applyObservedGlobalMatrix(technique, index)
}
