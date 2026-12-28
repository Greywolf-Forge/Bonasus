// SPDX-License-Identifier: MIT
package fxscan

type D3D9Inventory struct {
	ShaderOccurrences  int `json:"shader_occurrences"`
	Instructions       int `json:"instructions"`
	ConstantTables     int `json:"constant_tables"`
	Constants          int `json:"constants"`
	NameMatches        int `json:"exact_effect_parameter_name_matches"`
	UnresolvedNames    int `json:"unresolved_effect_parameter_names"`
	OpaqueInstructions int `json:"opaque_instructions"`
	OpaqueComments     int `json:"opaque_comments"`
}

func (s *D3D9Inventory) Include(p *D3D9Program) {
	s.ShaderOccurrences++
	s.Instructions += len(p.Instructions)
	s.ConstantTables += len(p.ConstantTables)
	s.OpaqueInstructions += p.OpaqueInstructions
	s.OpaqueComments += p.OpaqueComments
	for _, table := range p.ConstantTables {
		s.Constants += len(table.Constants)
		for _, c := range table.Constants {
			if c.EffectReference == "no-effect-context" {
				continue
			}
			if len(c.EffectParameters) == 1 {
				s.NameMatches++
			} else {
				s.UnresolvedNames++
			}
		}
	}
}
func (s *D3D9Inventory) Merge(x D3D9Inventory) {
	s.ShaderOccurrences += x.ShaderOccurrences
	s.Instructions += x.Instructions
	s.ConstantTables += x.ConstantTables
	s.Constants += x.Constants
	s.NameMatches += x.NameMatches
	s.UnresolvedNames += x.UnresolvedNames
	s.OpaqueInstructions += x.OpaqueInstructions
	s.OpaqueComments += x.OpaqueComments
}
