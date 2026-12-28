// SPDX-License-Identifier: MIT
package gamecore

var windowsStock string
var StockSHA = windowsStock

var windowsTagged string
var ports = windowsPorts()

func windowsPorts() []rulesPair {
	var selected []rulesPair
	for _, pair := range builtins {
		switch pair.retail {
		case StockRetailSHA:
			pair.image = StockSHA
		case andRetailSHA:
			pair.image = windowsTagged
		default:
			continue
		}
		if len(pair.image) == 64 {
			selected = append(selected, pair)
		}
	}
	return selected
}
